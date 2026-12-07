package document

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

func HeadingName(text string) string {
	return norm.NFC.String(strings.Join(strings.Fields(text), " "))
}

func (d *Document) NamedSection(heading string) (*Document, int) {
	name := HeadingName(heading)
	for index, block := range d.Blocks {
		if block.Kind != "heading" || HeadingName(block.Text()) != name {
			continue
		}
		section := New()
		section.Blocks = nil
		for _, source := range d.Blocks[index:d.Section(index)] {
			clone := source.Clone()
			clone.Folded = false
			section.Blocks = append(section.Blocks, clone)
		}
		return section, index
	}
	return nil, -1
}
