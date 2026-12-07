package document

import "testing"

func TestNamedSection(t *testing.T) {
	doc := New()
	first := NewBlock("heading", "架构  设计")
	first.Level = 2
	child := NewBlock("heading", "子标题")
	child.Level = 3
	next := NewBlock("heading", "下节")
	next.Level = 2
	doc.Blocks = []*Block{first, NewBlock("paragraph", "正文"), child, NewBlock("paragraph", "子内容"), next}
	section, index := doc.NamedSection("架构 设计")
	if index != 0 || section == nil || len(section.Blocks) != 4 {
		t.Fatalf("section = %+v at %d", section, index)
	}
	section.Blocks[1].Runs[0].Text = "修改"
	if doc.Blocks[1].Text() != "正文" {
		t.Fatal("section shares writable source blocks")
	}
	if missing, index := doc.NamedSection("不存在"); missing != nil || index != -1 {
		t.Fatal("missing heading resolved")
	}
}

func TestNamedSectionNormalizedFirstMatch(t *testing.T) {
	doc := New()
	first := NewBlock("heading", "Cafe\u0301\t设计")
	first.Level = 2
	second := NewBlock("heading", "Café 设计")
	second.Level = 2
	doc.Blocks = []*Block{first, NewBlock("paragraph", "First"), second, NewBlock("paragraph", "Second")}
	section, index := doc.NamedSection("Café 设计")
	if index != 0 || len(section.Blocks) != 2 || section.Blocks[1].Text() != "First" {
		t.Fatalf("wrong normalized section: %+v at %d", section, index)
	}
}
