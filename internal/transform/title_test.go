package transform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func titleConfig(root string) Config {
	cfg := baseConfig("description")
	cfg.Enable["title"] = true
	cfg.Root = root
	return cfg
}

func TestSchemaTitleFromStructTag(t *testing.T) {
	root := t.TempDir()
	src := "package dto\n\ntype OcrResponseItem struct {\n" +
		"\tText string `json:\"text\" title:\"识别文本\"`\n" +
		"\tBox  [4]int `json:\"box\" title:\"区域坐标\" example:\"42,54,378,85\"`\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(root, "ocr.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	lines := []string{
		"components:",
		"  schemas:",
		"    dto.OcrResponseItem:",
		"      properties:",
		"        box:",
		"          example:",
		"          - 42",
		"          items:",
		"            type: integer",
		"          type: array",
		"          uniqueItems: false",
		"        text:",
		"          type: string",
		"      type: object",
		"info:",
		"  title: 众马模型推理",
	}

	d, st := runTransform(t, lines, titleConfig(root))
	for _, want := range []string{"        title: 区域坐标", "        title: 识别文本", "  title: 众马模型推理"} {
		if !strings.Contains(d.Text(), want) {
			t.Errorf("missing %q in output:\n%s", want, d.Text())
		}
	}
	if st.TitleCount != 2 {
		t.Fatalf("TitleCount = %d, want 2", st.TitleCount)
	}

	second, _ := runTransform(t, strings.Split(d.Text(), "\n"), titleConfig(root))
	if second.Text() != d.Text() {
		t.Fatalf("title transform is not idempotent:\nfirst:\n%s\nsecond:\n%s", d.Text(), second.Text())
	}
}

func TestSchemaTitleSurvivesNullableRebuild(t *testing.T) {
	root := t.TempDir()
	src := "package dto\n\ntype Response struct {\n" +
		"\tData string `json:\"data\" title:\"数据\"`\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(root, "response.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	lines := []string{
		"components:",
		"  schemas:",
		"    dto.Response:",
		"      properties:",
		"        data:",
		"          description: 恒为 null",
		"          type: string",
		"          x-nullable: true",
		"      type: object",
	}

	d, st := runTransform(t, lines, titleConfig(root))
	want := "        data:\n          description: 恒为 null\n          title: 数据\n          type: 'null'"
	if !strings.Contains(d.Text(), want) {
		t.Fatalf("nullable lost title; got:\n%s\nwant block:\n%s", d.Text(), want)
	}
	if st.TitleCount != 1 || st.NullCount != 1 {
		t.Fatalf("stats = %+v", st)
	}
}
