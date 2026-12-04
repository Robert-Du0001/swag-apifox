package transform

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"unicode"

	"github.com/Robert-Du0001/swag-apifox/internal/document"
)

// SchemaTitle restores the `title` struct tag support that swag v1 had.
//
// swag v2's OpenAPI 3.1 field parser (field_parserv3.go) never reads the
// `title` tag, even though the Swagger 2.0 parser still does. Rather than
// forcing projects back to Swagger 2.0, this transformer reads the tags
// directly from Go source and writes them into components.schemas properties.
type SchemaTitle struct{}

func (t *SchemaTitle) Name() string { return "title" }

// Strip removes property-level title lines from components.schemas so a
// changed Go tag always wins on the next run (--skip-swag included).
func (t *SchemaTitle) Strip(doc *document.Document) {
	start, end := schemasRange(doc.Lines)
	if start < 0 {
		return
	}
	for i := start; i <= end && i < len(doc.Lines); i++ {
		if document.Indent(doc.Lines[i]) != 10 || !strings.HasPrefix(strings.TrimSpace(doc.Lines[i]), "title:") {
			continue
		}
		doc.Lines = append(doc.Lines[:i], doc.Lines[i+1:]...)
		end--
		i--
	}
}

func (t *SchemaTitle) Apply(ctx *Context) ([]document.Edit, error) {
	if ctx.Config.Root == "" {
		return nil, nil
	}
	titles, err := collectStructTitles(ctx.Config.Root)
	if err != nil || len(titles) == 0 {
		return nil, err
	}
	if ctx.TitleLines == nil {
		ctx.TitleLines = map[int]string{}
	}

	lines := ctx.Doc.Lines
	start, end := schemasRange(lines)
	if start < 0 {
		return nil, nil
	}

	var edits []document.Edit
	for _, n := range ctx.Nodes {
		if n.Indent != 4 || n.Start <= start || n.Start > end {
			continue
		}
		props := titles[n.Key]
		if len(props) == 0 {
			continue
		}

		var properties *document.Node
		for i := range ctx.Nodes {
			pn := &ctx.Nodes[i]
			if pn.Indent == 6 && pn.Key == "properties" && pn.Start > n.Start && pn.Start < n.End {
				properties = pn
				break
			}
		}
		if properties == nil {
			continue
		}

		for i := range ctx.Nodes {
			p := &ctx.Nodes[i]
			if p.Indent != 8 || p.Start <= properties.Start || p.Start >= properties.End {
				continue
			}
			title, ok := props[p.Key]
			if !ok {
				continue
			}
			line := document.Spaces(p.Indent+2) + "title: " + document.FormatLabel(title)
			if hasSchemaTitleXNullable(lines, *p) {
				// Nullable rebuilds the whole node. Hand it the title line so
				// both edits stay on the same original line index.
				ctx.TitleLines[p.Start] = line
			} else {
				edits = append(edits, document.Edit{
					Index: titleInsertIndex(lines, *p),
					Lines: []string{line},
					Order: 4,
				})
			}
			ctx.Stats.TitleCount++
		}
	}
	return edits, nil
}

// schemasRange returns the inclusive line range of the `schemas:` block.
func schemasRange(lines []string) (int, int) {
	for i, line := range lines {
		if document.Indent(line) != 0 || strings.TrimSpace(line) != "components:" {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if document.IsBlank(lines[j]) {
				continue
			}
			ind := document.Indent(lines[j])
			if ind == 0 {
				break
			}
			if ind != 2 || strings.TrimSpace(lines[j]) != "schemas:" {
				continue
			}
			end := j + 1
			for end < len(lines) {
				if !document.IsBlank(lines[end]) && document.Indent(lines[end]) <= 2 {
					break
				}
				end++
			}
			return j, end - 1
		}
	}
	return -1, -1
}

func hasSchemaTitleXNullable(lines []string, n document.Node) bool {
	for i := n.Start + 1; i <= n.End && i < len(lines); i++ {
		if document.Indent(lines[i]) == n.Indent+2 && reXNullable.MatchString(lines[i]) {
			return true
		}
	}
	return false
}

// titleInsertIndex keeps swag's alphabetical key order: description, example,
// items, title, type, uniqueItems. If no later key exists, append after the
// node's last non-blank line so nested lists stay intact.
func titleInsertIndex(lines []string, n document.Node) int {
	props := document.ReadNode(lines, n).Props
	keys := make([]string, 0, len(props))
	for key := range props {
		if key > "title" {
			keys = append(keys, key)
		}
	}
	if len(keys) > 0 {
		sort.Strings(keys)
		return props[keys[0]].Index
	}
	idx := n.End
	for idx > n.Start && document.IsBlank(lines[idx]) {
		idx--
	}
	return idx + 1
}

// collectStructTitles indexes every Go struct field carrying a `title` tag
// under the schema name swag uses (package.Struct) and its JSON property name.
func collectStructTitles(root string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (name == ".git" || name == "vendor" || name == "node_modules" || name == "docs" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			// swag tolerates unrelated/unbuildable files too; do not fail the build.
			return nil
		}
		pkg := file.Name.Name
		ast.Inspect(file, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok || st.Fields == nil {
				return true
			}
			for _, field := range st.Fields.List {
				if field.Tag == nil || len(field.Names) == 0 {
					continue
				}
				tag := reflect.StructTag(strings.Trim(field.Tag.Value, "`"))
				title := tag.Get("title")
				if title == "" {
					continue
				}
				name := jsonFieldName(tag.Get("json"))
				if name == "" {
					name = lowerFirst(field.Names[0].Name)
				}
				key := pkg + "." + ts.Name.Name
				if out[key] == nil {
					out[key] = map[string]string{}
				}
				out[key][name] = title
			}
			return true
		})
		return nil
	})
	return out, err
}

func jsonFieldName(tag string) string {
	name := strings.TrimSpace(strings.Split(tag, ",")[0])
	if name == "-" {
		return ""
	}
	return name
}

func lowerFirst(s string) string {
	rs := []rune(s)
	if len(rs) == 0 {
		return s
	}
	rs[0] = unicode.ToLower(rs[0])
	return string(rs)
}
