package wiki

import (
	"path"
	"strings"
	"unicode/utf8"
)

type Embed struct {
	Start, End int
	Target     string
	Heading    string
	Label      string
}

func isNonNoteEmbedTarget(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	if strings.HasSuffix(lower, ".db.md") || strings.HasSuffix(lower, ".excalidraw.svg") || strings.HasSuffix(lower, ".excalidraw") {
		return true
	}
	switch strings.ToLower(path.Ext(lower)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico", ".avif", ".tif", ".tiff", ".heic", ".heif",
		".pdf", ".epub", ".html", ".htm", ".mdz",
		".mp4", ".mov", ".webm", ".mp3", ".wav", ".m4a", ".ogg", ".flac", ".zip":
		return true
	}
	return false
}

func ParseSectionRef(raw string) (target, heading string, ok bool) {
	ref, _, _ := strings.Cut(strings.TrimSpace(raw), "|")
	target, heading, ok = strings.Cut(ref, "#")
	target, heading = strings.TrimSpace(target), strings.TrimSpace(heading)
	if !ok || target == "" || heading == "" || strings.ContainsAny(target, "[]\r\n\x00:") || strings.ContainsAny(heading, "[]\r\n\x00") || isNonNoteEmbedTarget(target) {
		return "", "", false
	}
	return target, heading, true
}

func Embeds(text string) []Embed {
	var out []Embed
	comments := htmlCommentSpans(text)
	fence := ""
	inline := 0
	for offset := 0; offset < len(text); {
		end := strings.IndexByte(text[offset:], '\n')
		if end < 0 {
			end = len(text) - offset
		}
		line := text[offset : offset+end]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			marker := trimmed[0]
			count := 0
			for count < len(trimmed) && trimmed[count] == marker {
				count++
			}
			if fence == "" {
				fence = trimmed[:count]
			} else if marker == fence[0] && count >= len(fence) {
				fence = ""
			}
		} else if fence == "" && !strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "\t") {
			for index := 0; index < len(line); {
				if line[index] == '\\' {
					index += min(2, len(line)-index)
					continue
				}
				if line[index] == '`' {
					stop := index + 1
					for stop < len(line) && line[stop] == '`' {
						stop++
					}
					if inline == 0 {
						inline = stop - index
					} else if inline == stop-index {
						inline = 0
					}
					index = stop
					continue
				}
				if inline != 0 || !strings.HasPrefix(line[index:], "![[") {
					index++
					continue
				}
				stop := strings.Index(line[index+3:], "]]")
				if stop < 0 {
					break
				}
				stop += index + 5
				raw := line[index+3 : stop-2]
				target, heading, ok := ParseSectionRef(raw)
				_, hidden := inSpans(offset+index, comments)
				if ok && !hidden {
					_, label, _ := strings.Cut(raw, "|")
					out = append(out, Embed{offset + index, offset + stop, target, heading, label})
				}
				index = stop
			}
		}
		offset += end + 1
	}
	return out
}

// OpenWithEmbed distinguishes a section embed from a regular link completion.
func OpenWithEmbed(text string) (start int, typed string, embed bool, ok bool) {
	at := strings.LastIndex(text, "[[")
	if at < 0 {
		return 0, "", false, false
	}
	embed = at > 0 && text[at-1] == '!'
	typed = text[at+2:]
	if strings.ContainsAny(typed, "[]\n") || utf8.RuneCountInString(typed) > 60 {
		return 0, "", false, false
	}
	return at, typed, embed, true
}

// RenameTag renames the tag from, ignoring case, to to in text, and the
// tags under it with it: #工作/2026 follows #工作. A tag named to already
// is where from merges.
