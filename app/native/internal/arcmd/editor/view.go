package editor

import (
	"fmt"
	"image"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/i18n"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/mermaid"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/tex"
	"github.com/egoist/mygo/ui"
)

type layoutPageKey struct {
	has                          bool
	page                         Page
	fontSize, lineHeight, column float32
	fontFamily                   string
	fontWeight                   int
	noteKey                      string
	codeNoWrap                   bool
	noWideTables                 bool
	zoom                         float32
	fullWidth                    bool
}

func sameLayoutPageKey(a, b layoutPageKey) bool {
	return a.has == b.has &&
		a.fontSize == b.fontSize &&
		a.lineHeight == b.lineHeight &&
		a.fontFamily == b.fontFamily &&
		a.fontWeight == b.fontWeight &&
		a.column == b.column &&
		a.zoom == b.zoom &&
		a.fullWidth == b.fullWidth &&
		a.noteKey == b.noteKey &&
		a.codeNoWrap == b.codeNoWrap &&
		a.noWideTables == b.noWideTables &&
		samePage(a.page, b.page)
}

const (
	blurIdle uint8 = iota
	blurClear
	blurHold
)

type Editor struct {
	ime             imeClient
	noteSections    map[string]*noteSectionCache
	noteAncestors   map[string]bool
	noteSectionRows []int
	loadNoteSection func(string) (NoteSection, error)
	openNoteSection func(string)
	// Locked keeps the editor read-only for good: documents FreeFolio only
	// shows through a converter, whose files it never writes. SetReadOnly
	// cannot lift it and the lock button is disabled.
	Locked           bool
	exportErr        error
	spaceWidths      map[ui.Font]float32
	notesDoc         *document.Document
	notesRevision    uint64
	notesKey         string
	noteRefs         []noteReferences
	noteOrder        []string
	imageResize      imageResize
	// imageChosen is the picture the user clicked: only it shows its
	// controls (resize handles, zoom), and only while the caret stays on it.
	imageChosen  string
	linkRevision uint64
	wikiHover    wikiHoverState
	services     ui.Services
	pairs        []autoPair
	pairRevision uint64
	noAutoPair   bool
	hoverID      string
	*Buffer
	Scroll                    ui.ScrollState
	RequestFocus              bool
	handleIDs, decorationIDs  map[string]int
	rowIDs                    map[string]int
	rowSpace, decorationSpace spatialIndex
	rowYOff, decYOff          fenwick64
	handleYOff, foldYOff      fenwick64
	resizerYOff, outlineYOff  fenwick64
	handleEnds                []blockSliceEnd
	hasLazyY                  bool
	rows                      []row
	decorations               []decoration
	handles                   []blockHandle
	resizers                  []columnHandle
	cache                     map[string]cachedShape
	cacheClock                uint64
	heightHints               map[string]heightHint
	images                    map[string]ImageResource
	imageCaptionID            string
	// embedEdit is the address of an embed that cannot show, as it is
	// edited in its notice: the block's id and the draft (images.go).
	embedEdit                                      struct{ id, draft string }
	blurStage                                      uint8
	imageViewer                                    imageViewer
	width, height, viewport, padding, rightPadding float32
	cacheRevision                                  uint64
	resizePending                                  bool
	resizeScroll                                   float32
	windowResize                                   windowResize
	resizeBatch                                    bool
	resizeRemaining                                int
	layoutInputs                                   layoutInputs
	cacheTheme                                     ui.Theme
	ready, focused, dragging, reveal               bool
	selectionDrag                                  selectionDrag
	preferredX                                     float32
	vertical                                       bool
	lastInput                                      time.Time
	dragID                                         string
	dropIndex                                      int
	resizing                                       *columnHandle
	tableWidthDrag                                 tableWidthDrag
	tableWidthFocus                                string
	resizeX                                        float32
	menuOpen                                       bool
	menuID                                         string
	menuSub                                        string
	menuScroll                                     ui.ScrollState
	tableSel                                       tableSelection
	cellFillOpen, cellFillOpened                   bool
	foldButtons                                    []foldButton
	revealKey                                      [2]uint64
	find                                           finder
	revealAt                                       *ui.TextInputRange
	// lastAnnotation is the hand-drawn mark the bar's pen applies;
	// drawIn the new mark drawing itself; annotatePanel the mark picker.
	lastAnnotation, lastAnnotationColor string
	drawIn                              annotationReveal
	annotatePanel, annotatePanelOpened  bool
	reduceMotion                        bool
	markPop                             markPopover
	openReveal                          openReveal
	// refusedAt is when typing last reached the locked page.
	refusedAt   time.Time
	tableDanger bool
	attach      func()
	// pasteImage takes a picture pasted from the clipboard; dropFiles takes
	// files dragged in from another app or pasted, to go before the top-level
	// block at the index (-1: at the caret). fileOver is where files dragged
	// over the page would go, the y of the line showing it, or -1.
	pasteImage func([]byte)
	// contentEnd is the bottom of the last block; laidBlank whether the
	// layout left room for the starter.
	contentEnd                float32
	laidBlank                 bool
	dropFiles                 func([]string, int)
	fileOver                  float32
	fileDragInside            bool
	slashOpen                 bool
	slashQuery                string
	slashIndex                int
	slashDismissed            [2]string
	slashReveal               bool
	slashScroll               ui.ScrollState
	linkOpen                  bool
	linkURL                   string
	linkText                  string
	linkRange                 ui.TextInputRange
	linkOpened                bool
	pendingLink               linkSpan
	pendingLinkDown           ui.Point
	inlineEditing, laidInline string
	notes                     map[string]noteTarget
	noteReturn                int
	noteHasReturn             bool
	noteOriginID              string
	noteOriginOffset          int
	readingSize, readingLine  float32
	pageZoom                  float32
	onZoom                    func(float32)
	zoomWheelAccum            float32
	fontFamily                string
	fontWeight                int
	openLink                  func(string)
	// openVideo is the host's, and video the one playing (video.go).
	openVideo                                    func(string) (*ui.VideoPlayer, error)
	video                                        videoState
	outline                                      []outlineItem
	outlineState                                 outlineState
	minimap                                      minimapState
	minimapVirtual                               bool
	pointer                                      ui.Point
	pointerInside                                bool
	copiedID                                     string
	copiedAt                                     time.Time
	page                                         Page
	laidPage                                     layoutPageKey
	colorOpen                                    bool
	colorID                                      string
	langOpen                                     bool
	langID                                       string
	langAt                                       ui.Rect
	colorAt                                      ui.Rect
	words                                        int
	wordsRevision                                uint64
	wordsReady                                   bool
	wordCache                                    map[string]cachedWordCount
	accessDoc                                    *document.Document
	accessRev                                    uint64
	accessStart                                  int
	accessEnd                                    int
	accessVal                                    string
	directLinks, disableFind, hideReadOnlyNotice bool
	readOnlyNotice                               string
	hideFrontmatter                              bool
	propertyTypes                                map[string]string
	setPropertyType                              func(string, string) error
	propertyTags                                 func() []string
	laidFM                                       frontmatterLayoutKey
	// wiki completes the [[link]] being typed (wikilinks.go).
	wiki wikiState
	// footerH is the height the host's footer took the last frame.
	footerH float32
	// printing paints for paper: no caret, hints, controls or hover
	// (print.go).
	historyHighlights map[string]bool
	printing          bool
	printPageH        float32
	mapTablePreview   bool // compact cell metrics for read-only document map previews
	mapMathPreview    bool // compact formula width (no full-column \tag stretch) in document map
	mapListNumber     int  // explicit numbered-list ordinal for single-block document map previews
	mapListIndent     int  // original list indent level for numbered-list marker style (1., a., i.)
	// typewriter keeps the caret's line at the middle of the page; dim
	// fades the blocks but the caret's, as focus mode does.
	typewriter, dim bool
	// header is the page's icon and cover (header.go).
	header headerState
	// mathEditing is the math block the caret is in, which shows its TeX;
	// the others show the formula (math.go).
	mathEditing, laidMath       string
	mermaidEditing, laidMermaid string
	// htmlEditing is the HTML block the caret is in, which shows its
	// source; the others show what the HTML says (htmlview.go).
	htmlEditing, laidHTML string
	// loadImage is the host's image loader, which images within text use.
	copyPlainText bool
	loadImage     func(string) ImageResource
	retryImage    func(string)
	probeImage    func(string) ImageResource
	htmls         map[string]*htmlBox
	laidFindKey   string
	// laidProps is the propsKey the header was last laid out for.
	laidProps string
	// props are the frontmatter's properties as parsed from propsSource;
	// propsFolded folds them under their toggle (properties.go).
	propsSource       string
	props             []property
	propsFolded       bool
	setPropsFolded    func(bool)
	propsEdit         propsEditing
	bindings          map[string]Combo
	openWiki, openTag func(string)
	maths             map[string]mathShape
	tableWidths       map[string]cachedTableWidths
	mathGlyphs        map[mathGlyphKey]mathGlyph
	mermaids          map[string]mermaidShape
	mermaidLayouts    map[string]*ui.TextLayout
	codeLex           map[string]*codeLexCache
	codeNoWrap        bool
	// noWideTables keeps every table inside the text column (tableSpan).
	noWideTables     bool
	codeWrapOverride map[string]bool
	// codeOpen are the long code blocks opened from their fold; codeTall
	// those whose text, as laid out or estimated, stands taller than the
	// fold (codefold.go).
	codeOpen         map[string]bool
	codeTall         map[string]bool
	codeScrollX      map[string]float32
	codeBarDrag      string
	codeBarGrab      float32
	mermaidViewer    mermaidViewer
	dbHeights        map[string]float32
	dbDragID         string
	dbDragStartH     float32
	dbSyncedView     map[string]string
	dbPickerOpen     bool
	dbPickerQuery    string
	// bookmarks are the host's marks on the page (bookmarks.go).
	bookmarks bookmarkState
	// reserved are keys the host takes, which the page leaves alone.
	reserved []Combo
	// blocks is the block selection (blockselect.go).
	blocks blockSelection
	// column is the text column's width as last laid out.
	column float32
	// complete is the list of emoji and mentions being typed (complete.go);
	// autoSpace puts a space between Chinese and Latin text as it is typed.
	complete  completion
	autoSpace bool
	// goalEditing shows the box that takes a word goal of the writer's own.
	goalEditing bool
	goalText    string
	goalPopH    float32
	// cropper is the crop dialog (crop.go); cropImage the host's cut.
	cropper   imageCropper
	cropImage func(id, url string, r image.Rectangle)

	motion          motionState
	dragStartY      float32
	dragY           float32
	dragActive      bool
	inlineMath      inlineMathEdit
	inlineValidBox  tex.Box
	inlineValidID   string
	inlinePopRect   ui.Rect
	inlinePopLayout *ui.TextLayout
	inlinePopTextX  float32
	inlinePopTextY  float32
	inlinePopStart  int
	inlinePopLen    int
	smartBack       smartRollback
	mathFence       mathFenceRollback
	tableDrag       tableRowDrag
	tableColDrag    tableColDrag
	resizeMoved     bool
	scrollGlide     scrollGlideState
	scrollTrip      scrollTrip
	unfoldPending   bool
	taskAnim        map[string]time.Time
	imageEnter      imageEnterState
	captionedImages map[string]bool
	scrollBounds    ui.Rect
}

type row struct {
	noteSection    *noteSectionCache
	noteSectionKey string
	leafRevision   uint64
	// foldH is the height a folded code block's text keeps, 0 unfolded.
	foldH   float32
	leaf    document.Leaf
	layout  *textLayout
	rect    ui.Rect
	x, y    float32
	picture *imageFigure
	// number is the position of a numbered item in its list, from 1.
	number int
	// size is the font size, which sizes the row's hand-drawn marks.
	size        float32
	tableHeader bool
	// emptyColumn uses its outline as the hint, keeping the writing area clear.
	emptyColumn bool
	// Math geometry is relative to rect, so moving preceding paragraphs
	// also moves the formula and its preview without reshaping them.
	math       *tex.Box
	mathTop    float32
	mathScale  float32
	mathPanel  float32
	mathHidden bool
	mathErr    string
	mathError  *ui.TextLayout
	// html is an HTML block shown at rest, htmlTop where it starts.
	html    *htmlBox
	htmlTop float32

	mermaid       *mermaid.Diagram
	mermaidTop    float32
	mermaidScale  float32
	mermaidPanel  float32
	mermaidHidden bool
	mermaidErr    string
	mermaidError  *ui.TextLayout
	yApplied      float64
	dbEmbed       bool
	dbRect        ui.Rect
	dbPrintTitle  string
	dbPrintRows   [][]string
}

// decoration is what the page draws behind its text: the fill of a code
// block or callout, the bar of a quote, a table's cells.
type decoration struct {
	kind   string
	rect   ui.Rect
	header bool
	// table is the whole table a cell belongs to, which clips its header's
	// fill to the table's rounded corners; right and below draw the cell's
	// inner rules, so neighbouring cells share one hairline.
	table        ui.Rect
	right, below bool
	label        string
	// tone is a callout's color.
	tone string
	// depth is a nested quote's extra levels, one bar each.
	depth int
	// id is the block of a code block or table, whose hover controls act
	// on it.
	id      string
	ownerID string
	rowIdx  int
	colIdx  int
	// cols and rows are a table's column and row edges.
	cols, rows []float32
	// column identifies a column container; empty keeps its writing area
	// visible without focus.
	column         *document.Block
	empty          bool
	mermaidHidden  bool
	mermaidWellOff float32
	// foldable marks a code block long enough to fold, folded one that
	// shows only its first lines, and lines how many it holds.
	foldable, folded bool
	lines            int
	yApplied         float64
	dbEmbed          bool
}

// hovered reports whether the pointer is over r, with slack around it for
// controls drawn just outside, as a table's add bars are.
func (e *Editor) hovered(r ui.Rect, slack float32) bool {
	p := e.pointer
	return e.pointerInside && !e.selecting() && e.dragID == "" && p.X >= r.X-slack && p.X <= r.X+r.W+slack && p.Y >= r.Y-slack && p.Y <= r.Y+r.H+slack
}

// selecting reports a press that is dragging out a selection. A press that
// has not moved yet is a click: hover controls keep showing through it, so
// a click in a block does not make its controls vanish until the release.
func (e *Editor) selecting() bool { return e.dragging && e.selectionDrag.moved }

// copyButton is where a code block shows its copy button, left of cut.
func copyButton(d decoration) ui.Rect {
	return ui.Rect{X: d.rect.X + d.rect.W - 104, Y: d.rect.Y + 7, W: 66, H: 22}
}

// cutButton is where an editable code block shows its icon-only cut button,
// at the header's right end.
func cutButton(d decoration) ui.Rect {
	return ui.Rect{X: d.rect.X + d.rect.W - 34, Y: d.rect.Y + 7, W: 24, H: 22}
}

// languageButton is where a code block shows and picks its language.
func languageButton(d decoration) ui.Rect {
	if d.kind == "mermaid" {
		return mermaidLanguageButton(d)
	}
	return ui.Rect{X: d.rect.X + 12, Y: d.rect.Y + 7, W: 104, H: 22}
}

// codeLanguages are the languages the picker offers, by fence name.
var codeLanguages = []struct{ name, label string }{
	{"", "纯文本"}, {"go", "Go"}, {"javascript", "JavaScript"}, {"typescript", "TypeScript"}, {"python", "Python"},
	{"rust", "Rust"}, {"java", "Java"}, {"c", "C"}, {"cpp", "C++"}, {"csharp", "C#"}, {"swift", "Swift"},
	{"kotlin", "Kotlin"}, {"ruby", "Ruby"}, {"php", "PHP"}, {"bash", "Shell"}, {"sql", "SQL"},
	{"html", "HTML"}, {"css", "CSS"}, {"json", "JSON"}, {"yaml", "YAML"}, {"toml", "TOML"}, {"markdown", "Markdown"}, {"mermaid", "Mermaid"}, {"echarts", "ECharts"},
}

// languageLabel names a fence language for people.
func languageLabel(name string) string {
	for _, l := range codeLanguages {
		if strings.EqualFold(l.name, name) {
			return i18n.T(l.label)
		}
	}
	return name
}

// paintLanguage draws a code block's language button.
func (e *Editor) paintLanguage(p *ui.Painter, r ui.Rect, d decoration, t *ui.Theme) {
	label := languageLabel(d.label)
	if label == i18n.T("纯文本") || label == "" {
		label = "Plain Text"
	}
	span := ui.Span{Text: label, Size: 14, Color: t.Text}
	w, h := p.MeasureText(0, span)
	if e.langOpen && e.langID == d.id || e.hovered(languageButton(d), 0) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w + 26, H: r.H}, e.page.Hover, 4)
	}
	p.RichText(r.X+4, r.Y+(r.H-h)/2, 0, span)
	p.Icon(iconChevron, ui.Rect{X: r.X + 6 + w, Y: r.Y + 4, W: 14, H: 14}, e.page.Placeholder)
}

// calloutIconRect is a callout's icon at 100% zoom, which picks its color.
func calloutIconRect(d decoration) ui.Rect {
	return ui.Rect{X: d.rect.X + 16, Y: d.rect.Y + 17, W: 24, H: 24}
}

func (e *Editor) calloutIconBox(d decoration) ui.Rect {
	z := e.zoomFactor()
	return ui.Rect{X: d.rect.X + 16*z, Y: d.rect.Y + 17*z, W: 24 * z, H: 24 * z}
}

// calloutHue is the color of a callout's tone.
func (e *Editor) calloutHue(tone string, t *ui.Theme) ui.Color {
	return e.page.Callouts[tone].Icon
}

// calloutIcon tells the tones apart by more than color, as GitHub's alerts
// do: a note, a tip, something important, a warning, a caution.
func calloutIcon(tone string) *ui.SVG {
	switch tone {
	case "green":
		return iconBulb
	case "purple":
		return iconNotice
	case "yellow":
		return iconWarn
	case "red":
		return iconStop
	}
	return iconInfo
}

// CalloutName names a callout color for menus and the command bar.
func CalloutName(tone string) string {
	switch tone {
	case "green":
		return i18n.T("绿色 · 提示")
	case "purple":
		return i18n.T("紫色 · 重要")
	case "yellow":
		return i18n.T("黄色 · 警告")
	case "red":
		return i18n.T("红色 · 危险")
	}
	return i18n.T("蓝色 · 说明")
}

// blockHandle is the grip beside a top-level block, with the add button
// before it; top is where the block begins, where a dragged block drops.
type blockSliceEnd struct {
	rowEnd, decEnd, resEnd, foldEnd, outEnd int
}

type blockHandle struct {
	id       string
	index    int
	rect     ui.Rect
	top      float32
	yApplied float64
}

// plus is the add button left of the grip, as Notion's.
func (h blockHandle) plus() ui.Rect {
	r := h.rect
	r.X -= 26
	return r
}

// foldButton is the triangle that folds a heading or list item.
type foldButton struct {
	id     string
	rect   ui.Rect
	folded bool
	// always shows the triangle, as a toggle's, not only under the pointer.
	always   bool
	yApplied float64
}

func isList(kind string) bool { return kind == "bullet" || kind == "numbered" || kind == "task" }

type columnHandle struct {
	id             string
	col            int
	x, y, h, width float32
	widths         []float32
	yApplied       float64
}

// outlineDrag is a heading of the outline dragged to move its section.
type outlineDrag struct{ id string }

// outlineItem is a heading of the outline beside the page; the page
// title is one too.
type outlineItem struct {
	id, text string
	level    int
	y        float32
	yApplied float64
}

// pageTop is the room above the first block, as a page's top margin.
const pageTop = 48

// pageBottom is the room left below the last block, and starterRoom the
// more a blank document leaves for the starter.
const (
	pageBottom  = 140
	starterRoom = 120
)

// Keep exact, immutable inputs instead of JSON-encoding every paragraph on
// each resize frame. Runs are copied only when the shape actually changes.
type shapeStyle struct {
	font                                   ui.Font
	align, kind, language, revealed, notes string
	checked, header, noWrap                bool
}

type cachedShape struct {
	key      shapeStyle
	runs     []document.Run
	width    float32
	layout   *textLayout
	lastUsed uint64
}

type Options struct {
	Minimap           bool
	OutlineLeft       bool
	OutlineWidth      float32
	OutlineDensity    string
	LoadNoteSection   func(string) (NoteSection, error)
	OpenNoteSection   func(string)
	RevealNoteSection func(string)
	// HighlightBlocks is a view-only history overlay; it never changes content.
	HighlightBlocks  map[string]bool
	// EditWithAI captures the selection before the assistant takes focus.
	// An empty instruction opens OneBot for the user to type one; a preset
	// from the selection bar runs on the selection at once.
	EditWithAI func(instruction string)
	// AddToAI adds the selection to OneBot's input as a reference.
	AddToAI func()
	// Resizing keeps offscreen shaping cached during an interactive resize.
	// Hosts must clear it on release; the final layout is always exact.
	Resizing   bool
	NoAutoPair bool
	CodeNoWrap bool
	// NoWideTables keeps wide tables inside the text column instead of
	// letting them extend into the page's margins.
	NoWideTables         bool
	FontSize, LineHeight float32
	Zoom                 float32
	OnZoom               func(float32)
	FullWidth            bool
	// Column is the text column's width, 0 for 820 and FullColumn for the
	// page's. Code keeps its monospace.
	FontFamily    string
	FontWeight    int
	DocTitle      string
	Column        float32
	Width         float32
	Theme         *ui.Theme
	LoadImage     func(string) ImageResource
	RetryImage    func(string)
	ProbeImage    func(string) ImageResource
	CopyPlainText bool
	LoadRawImage  func(string) image.Image
	// OpenVideo, when set, opens the video of a picture that is a video's
	// poster (ImageResource.Video) to play in its place.
	OpenVideo func(url string) (*ui.VideoPlayer, error)
	// ReplaceImage selects a new file for a stable block ID. RevealImage
	// opens its local file (or nearest existing folder) in the file manager.
	ReplaceImage func(id, url string)
	RevealImage  func(url string)
	// CropImage, when set, lets a picture be cropped: the host keeps the
	// part r, in the picture's pixels, as a new file and points the
	// picture id at it.
	CropImage func(id, url string, r image.Rectangle)
	// Attach, when set, lets the slash menu insert images: the host picks
	// them and inserts them at the caret.
	Attach func()
	// DropFiles, when set, makes the page take files dragged in from other
	// apps and files pasted from the clipboard: at is the top-level block
	// they go before, len(Doc.Blocks) for the end, or -1 for the caret.
	// The host decides which files it can insert.
	DropFiles func(paths []string, at int)
	// PasteImage, when set, takes a picture pasted from the clipboard, as
	// PNG.
	PasteImage func(png []byte)
	// Page are the page's colors beyond Theme; empty ones follow Theme.
	Page     Page
	OpenLink func(string)
	// OpenWiki opens the document a [[link]] names, ⌘-clicked; OpenTag
	// shows the documents of a #tag. WikiSuggest lists the documents to
	// complete a [[link]] being typed with, by what is typed of its name.
	OpenWiki    func(name string)
	OpenTag     func(tag string)
	WikiSuggest func(typed string) []WikiItem
	// PropertyTypes applies this document's space schema without rewriting notes.
	PropertyTypes   map[string]string
	SetPropertyType func(name, kind string) error
	PropertyTags    func() []string
	// EmojiSuggest lists the emoji whose shortcodes match what is typed
	// after a colon, the best first.
	EmojiSuggest func(typed string) []EmojiItem
	// AutoSpace puts a space between Chinese and Latin letters or digits
	// as they are typed next to each other.
	AutoSpace   bool
	PreviewWiki func(name string) WikiPreview
	// Footer, when set, draws below the document, in the page's text
	// column: the host's backlinks.
	Footer func(c *ui.Context)
	// DrawAnnotations lets the marks in view draw themselves, one after
	// another, the first time this editor shows its document.
	DrawAnnotations bool
	// Typewriter keeps the caret's line in the middle of the page; Dim
	// fades every block but the caret's.
	Typewriter, Dim bool
	// PickCover, when set, lets the cover be a picture: the host picks one,
	// puts it beside the document and returns its URL.
	PickCover func(done func(url string))
	// Bindings rebind the editor's commands (DefaultBindings) to other
	// keys; a command left out keeps its default.
	Bindings map[string]Combo
	// Outline opens the outline right of the page; SetOutline, when set,
	// shows the outline's buttons and keeps what the reader picks. Without
	// it the page has no outline, as in thumbnails.
	Outline    bool
	SetOutline func(open bool)
	// PropertiesFolded keeps the note properties section collapsed across
	// documents and restarts when SetPropertiesFolded is provided.
	PropertiesFolded    bool
	SetPropertiesFolded func(folded bool)
	// Bookmarks are the top-level blocks bookmarked, by ID, with the label
	// the reader gave each ("" for none). ToggleBookmark, when set, shows
	// them: a mark beside each, which takes it away, and a section of the
	// outline; LabelBookmark names one. BookmarkKey is the key that toggles
	// one, for tooltips.
	Bookmarks      map[string]string
	ToggleBookmark func(id string)
	LabelBookmark  func(id, label string)
	BookmarkKey    string
	// Reserved are keys the host handles, which the page does not take
	// even where it would, as ⌃⌘↑ would move the caret.
	Reserved []Combo
	// Reader behavior flags (used by BookView's embedded read-only chapter editors).
	DirectLinks        bool
	DisableFind        bool
	HideReadOnlyNotice bool
	ReadOnlyNotice     string
	HideFrontmatter    bool
	CompactMargins     bool
	// Preview renders a scrollable read-only thumbnail without taking focus or
	// editing input. ScrollbarScale compensates for an outer Scale transform.
	Preview        bool
	ScrollbarScale float32
}

func New(markdown string) *Editor { return FromOwnedDocument(ImportMarkdown(markdown)) }
func FromDocument(doc *document.Document) *Editor {
	return newEditorWithBuffer(newBuffer(doc))
}

// FromOwnedDocument creates an Editor that takes ownership of doc without cloning
// it. Callers must not mutate or reuse doc elsewhere.
func FromOwnedDocument(doc *document.Document) *Editor {
	return newEditorWithBuffer(newOwnedBuffer(doc))
}

func newEditorWithBuffer(buf *Buffer) *Editor {
	// The color button starts out as a yellow highlighter.
	return &Editor{Buffer: buf, cache: make(map[string]cachedShape), images: make(map[string]ImageResource), dropIndex: -1, lastAnnotation: "wavy",
		wiki: wikiState{dismissed: -1}, complete: completion{dismissed: -1}}
}
func (e *Editor) ReplaceText(r *ui.TextInputRange, text string) {
	if e.ReadOnly {
		if e.readOnlySpace && text == " " && r == nil {
			e.readOnlySpace = false
			return
		}
		e.readOnlySpace = false
		e.refused = true
		return
	}
	e.readOnlySpace = false
	e.editImageCaption()
	e.clearBlocks()
	if e.autoSpace {
		// Typed at the caret, or committed by an input method in place of
		// what it was composing.
		if m, composing := e.MarkedRange(); composing && (r == nil || *r == m) {
			text = e.spaced(text, m.Start)
		} else if r == nil && e.Anchor == e.Caret {
			text = e.spaced(text, e.Caret)
		}
	}
	if !e.pairInput(r, text) {
		e.Buffer.ReplaceText(r, text)
	}
	e.reveal, e.vertical = true, false
	leaf := e.Engine.LeafAt(e.Caret)
	if e.isSlashDismissed(leaf.Block.ID) && (!strings.HasPrefix(leaf.Block.Text(), "/") || (text == "/" && leaf.Block.Text() == "/")) {
		e.clearSlashDismissed(leaf.Block.ID)
	}
}
func (e *Editor) SetMarkedText(r *ui.TextInputRange, text string, selected ui.TextInputRange) {
	if e.ReadOnly {
		e.refused = e.refused || text != ""
		return
	}
	if text == "" {
		e.cancelComposition()
		return
	}
	e.readOnlySpace = false
	e.editImageCaption()
	e.Buffer.SetMarkedText(r, text, selected)
	e.reveal = true
}

func View(c *ui.Context, e *Editor, o Options) ui.Element {
	e.services = c.Services()
	// The client lives in the editor, so its address, which MyGo compares
	// frame to frame to keep the input method's session, stays the same.
	e.ime.e = e
	// Native window drags do not go through a split divider or the host's
	// panel animation. Detect them here, including in detached windows.
	if e.windowResize.active(c) {
		e.windowResize.pending = true
		o.Resizing = true
	}
	e.noAutoPair, e.autoSpace, e.codeNoWrap, e.noWideTables = o.NoAutoPair, o.AutoSpace, o.CodeNoWrap, o.NoWideTables
	if e.ReadOnly {
		o.Attach = nil
		o.DropFiles = nil
		o.PasteImage = nil
		o.ReplaceImage = nil
		o.PickCover = nil
		o.CropImage = nil
	}
	e.page = pageOf(o.Page, o.Theme)
	e.attach = o.Attach
	e.cropImage = o.CropImage
	e.dropFiles, e.pasteImage = o.DropFiles, o.PasteImage
	e.typewriter, e.dim, e.bindings = o.Typewriter, o.Dim, o.Bindings
	e.onZoom = o.OnZoom
	if !e.openReveal.checked {
		e.openReveal = openReveal{checked: true, pending: o.DrawAnnotations && hasAnnotations(e.Doc.Blocks)}
	}
	e.openWiki, e.openTag, e.openLink = o.OpenWiki, o.OpenTag, o.OpenLink
	e.propertyTypes, e.setPropertyType, e.propertyTags = o.PropertyTypes, o.SetPropertyType, o.PropertyTags
	e.setPropsFolded = o.SetPropertiesFolded
	if o.SetPropertiesFolded != nil && e.propsFolded != o.PropertiesFolded {
		e.propsFolded = o.PropertiesFolded
		e.ready = false
	}
	e.directLinks, e.disableFind, e.hideReadOnlyNotice, e.hideFrontmatter = o.DirectLinks, o.DisableFind, o.HideReadOnlyNotice, o.HideFrontmatter
	e.readOnlyNotice = o.ReadOnlyNotice
	e.header.pickCover = o.PickCover
	e.bookmarks.marks, e.bookmarks.toggle, e.bookmarks.label, e.bookmarks.key = o.Bookmarks, o.ToggleBookmark, o.LabelBookmark, o.BookmarkKey
	e.reserved = o.Reserved
	e.copyPlainText = o.CopyPlainText
	e.loadNoteSection, e.openNoteSection = o.LoadNoteSection, o.OpenNoteSection
	e.loadImage = o.LoadImage
	e.retryImage = o.RetryImage
	e.probeImage = o.ProbeImage
	e.openVideo = o.OpenVideo
	e.sync()
	if e.imageCaptionID != "" && e.Engine.LeafAt(e.Caret).Block.ID != e.imageCaptionID {
		e.imageCaptionID, e.ready = "", false
	}
	if !o.Preview {
		e.findShortcuts(c)
		e.revealCaret()
	}
	e.watchMath()
	e.watchMermaid()
	e.watchHTML()
	e.watchInline()
	pane := ui.Column(c).Grow(1).MinHeight(0).MinWidth(0)
	e.reduceMotion = c.Preferences().ReduceMotion
	if e.viewport <= 0 {
		_, e.viewport = c.Size()
	}
	if e.noteSectionsStale() {
		e.ready = false
	}
	e.layoutForView(c, o)
	if e.syncVisibleImages(c, o) {
		// Recovery controls depend on the resolved state as well as dimensions.
		e.layout(o)
	}
	e.updateMotion(c.Now(), o)
	// Property fields and wrapped tags get their actual height from MyGo's
	// layout. Keep the initial estimate out of both painting and block motion;
	// the first visible frame must already use the measured header height.
	waitingForProperties := !o.HideFrontmatter && !e.header.fmVisible && !e.header.fmEditing &&
		!e.propsFolded && e.header.propsRect.H > 0 && e.propsEdit.height == 0
	if waitingForProperties {
		e.motion.ready = false
		c.After(0)
	}
	e.pruneBlocks()
	if !o.Preview {
		e.announceBlocks(c)
		e.watchSlash()
		e.watchWiki(o.WikiSuggest)
		e.watchComplete(c.Now(), o.EmojiSuggest, o.WikiSuggest)
	}
	var surface ui.Element
	pane.Children(func() {
		if e.viewport > 0 {
			height := e.scrollContentHeight(o.Footer != nil)
			e.outlineState.scrollMax = max(0, max(height, e.viewport)-e.viewport)
		}
		e.stepJump(c)
		e.stepScrollGlide(c)
		e.stepScrollTrip(c)
		if e.revealAt != nil && e.viewport > 0 {
			// A find match scrolls to a third of the way down the page.
			if r, _, ok := e.BoundsForRange(*e.revealAt); ok && (r.Y < e.Scroll.Y+20 || r.Y+r.H > e.Scroll.Y+e.viewport-32) {
				e.glideScrollTo(c, max(0, r.Y-e.viewport/3), 0.055)
			}
			e.revealAt = nil
		}
		if e.reveal && e.viewport > 0 {
			e.revealCodeCaret()
		}
		if e.reveal && e.viewport > 0 && e.typewriter {
			// The caret's line stays in the middle of the page.
			if r, _, ok := e.BoundsForRange(ui.TextInputRange{Start: e.Caret, End: e.Caret}); ok {
				e.glideScrollTo(c, max(0, r.Y+r.H/2-e.viewport/2), 0.050)
			}
			e.reveal = false
		}
		if e.reveal && e.viewport > 0 {
			r, _, ok := e.BoundsForRange(ui.TextInputRange{Start: e.Caret, End: e.Caret})
			if ok {
				if r.Y < e.Scroll.Y+20 {
					e.glideScrollTo(c, max(0, r.Y-20), 0.042)
				} else if r.Y+r.H > e.Scroll.Y+e.viewport-32 {
					e.glideScrollTo(c, max(0, r.Y+r.H-e.viewport+32), 0.042)
				}
			}
			e.reveal = false
		}
		scroll := ui.Scroll(c.Key("page-scroll")).Grow(1).MinHeight(0)
		if o.Preview && o.ScrollbarScale > 0 && o.ScrollbarScale < 1 {
			inv := 1 / o.ScrollbarScale
			scroll.ScrollbarStyle(ui.ScrollbarStyle{
				TrackWidth: 12 * inv,
				ThumbWidth: 6 * inv,
				MinLength:  24 * inv,
			})
		}
		// Bounds are the last frame's: none yet in the first frame of a new
		// document, where the window's height stands in, or painting would
		// cull every row as out of view and nothing would draw until
		// another frame came.
		// The box as laid out, before transforms: a scaled thumbnail shows all
		// its rows.
		e.viewport = scroll.LayoutBounds().H
		if e.viewport <= 0 {
			_, e.viewport = c.Size()
		}
		e.scrollBounds = scroll.Bounds()
		if !o.Preview {
			e.stepSelectionDrag(c, scroll)
		}
		scroll.TrackScroll(&e.Scroll)
		scroll.Children(func() {
			height := e.scrollContentHeight(o.Footer != nil)
			// The surface and what is placed over it scroll together in one
			// box: placed elements stay where the scroll's content was laid
			// out, not where it scrolled to.
			e.outlineState.scrollMax = max(0, max(height, e.viewport)-e.viewport)
			e.revealPending(c)
			content := ui.Box(c.Key("page-content")).Width(o.Width).Height(max(height, e.viewport)).Shrink(0)
			if waitingForProperties {
				content.Invisible()
			}
			if o.Preview {
				content.Disabled(true)
			}
			content.Children(func() {
				surface = ui.Box(c.Key("writing-surface")).Width(o.Width).Height(max(height, e.viewport)).Shrink(0).
					HandleTextInput(&e.ime).Role(ui.RoleTextField).Label(i18n.T("文档")).FocusRing(false)
				accessTextValue(surface.Access, e.accessText)
				e.accessStructure(c)
				if e.RequestFocus && !waitingForProperties {
					e.blurStage = blurIdle
					// The editor reveals the caret explicitly. Returning focus from
					// a table control must not scroll to an older offscreen caret.
					surface.Focus(ui.FocusOptions{PreventScroll: true})
					e.lastInput = c.Now()
					e.RequestFocus = false
				}
				switch e.blurStage {
				case blurHold:
					if surface.Focused() {
						// Hold focus on a 0x0 non-text sink for one frame so any
						// dismissed overlay (selection bar, slash menu, etc.) prunes
						// without restoreFocus snapping focus back to the surface.
						ui.Box(c.Key("blur-sink")).Absolute().Size(0, 0).Opacity(0).PassThrough().
							FocusRing(false).AccessHidden(true).Focus(ui.FocusOptions{PreventScroll: true})
						e.blurStage = blurClear
						c.After(0)
					} else {
						e.blurStage = blurIdle
					}
				case blurClear:
					ui.Box(c.Key("blur-sink")).Hidden(true)
					e.blurStage = blurIdle
				}
				if e.blocks.marqueeArm && !e.blocks.marquee {
					e.focused = e.focused && surface.Focused()
				} else {
					e.focused = surface.Focused()
				}
				px, py, geomInside := surface.PointerPosition()
				inside := geomInside && content.Hovered()
				e.pointer, e.pointerInside = ui.Point{X: px, Y: py}, inside
				e.fileOver = -1
				e.fileDragInside = false
				if o.DropFiles != nil {
					// A file drag keeps the pointer's position up to date, so
					// the frame after the drop still has where it landed.
					at, line := e.fileDropAt(py)
					if surface.FileDragOver() {
						e.fileOver = line
						e.fileDragInside = geomInside
					}
					if files := surface.DroppedFiles(); len(files) > 0 {
						o.DropFiles(files, at)
					}
				}
				// Fold arrows show for the block under the pointer, so the
				// cursor below reads this frame's block, not the last one's.
				e.hoverID = ""
				if inside {
					if i := sort.Search(len(e.handles), func(i int) bool { return e.indexedHandle(i).top > py+4 }) - 1; i >= 0 {
						e.hoverID = e.indexedHandle(i).id
					}
				}
				switch {
				case e.dragID != "", e.tableDrag.active, e.tableColDrag.active:
					surface.Cursor(ui.CursorGrabbing)
				case e.resizing != nil || e.hoveredResizer() != nil:
					surface.Cursor(ui.CursorResizeEW)
				case e.codeBarDrag != "", e.blocks.marquee:
					surface.Cursor(ui.CursorDefault)
				case e.dragging || !inside:
				case !e.ReadOnly && inside && !e.inInlineMathPopover(px, py) && e.inSideMargin(px, py):
					if cursor, ok := e.hoverCursor(c.Modifiers(), px, py); ok {
						surface.Cursor(cursor)
					} else {
						surface.Cursor(ui.CursorDefault)
					}
				default:
					if _, ok := e.hoveredGap(); ok {
						// A click here adds a paragraph rather than placing the caret.
						surface.Cursor(ui.CursorPointer)
					} else if cursor, ok := e.hoverCursor(c.Modifiers(), px, py); ok {
						surface.Cursor(cursor)
					}
				}
				services := c.Services()
				surface.HandleInput(func(ev ui.InputEvent) bool {
					return e.input(ev, services.ReadClipboard, services.WriteClipboard, o.OpenLink)
				})
				surface.ContextMenu(func(menu *ui.Menu) {
					if o.EditWithAI != nil && !e.ReadOnly {
						menuAction(menu, i18n.T("用 OneBot 修改"), func() { o.EditWithAI("") })
						menu.Separator()
					}
					if !e.ReadOnly {
						menuAction(menu, i18n.T("清除格式"), e.ClearFormatting)
					}
					menuAction(menu, i18n.T("加粗"), func() { e.Wrap("**") })
					menuAction(menu, i18n.T("斜体"), func() { e.Wrap("*") })
					menuAction(menu, i18n.T("插入表格"), func() { e.Engine.Insert(document.Table(3, 3)); e.RequestFocus = true })
					if leaf := e.Engine.LeafAt(e.Caret); !e.ReadOnly && leaf.Block != nil && leaf.Block.Kind == "cell" {
						menu.Separator()
						e.tableLineItems(menu, leaf.Block)
					}
				})
				caret := !e.ReadOnly && e.focused && (c.Now().Sub(e.lastInput) < time.Second || c.Now().UnixMilli()/530%2 == 0)
				if !e.ReadOnly && e.focused {
					c.After(530 * time.Millisecond)
				}
				e.reduceMotion = c.Preferences().ReduceMotion
				surface.Draw(func(p *ui.Painter, r ui.Rect) { e.paint(p, r, o.Theme, caret) })
				// Beside the surface, not in it: the surface takes the
				// pointer's presses before anything inside it.
				if !e.ReadOnly {
					e.starter(c)
					e.headerControls(c)
					e.tableWidthControls(c)
				}
				if !o.HideFrontmatter {
					if e.header.fmVisible || e.header.fmEditing {
						e.frontmatterControls(c)
					} else {
						e.propertiesView(c)
					}
				}
				e.imageControls(c, o)
				e.noteSectionControls(c, o)
				e.videoControls(c)
				e.bookmarkMarks(c)
				if o.Footer != nil {
					footer := ui.Column(c.Key("page-footer")).Absolute().Left(e.padding).Top(e.footerTop()).Width(e.bodyWidth())
					footer.Children(func() { o.Footer(c) })
					if h := footer.LayoutBounds().H; h != e.footerH {
						e.footerH = h
						c.After(0)
					}
				}
			})
		})
		e.fitOutline(o)
		e.outlineView(c, pane)
		e.minimapReserve(o)
		e.minimapView(c, pane, o.Theme, 0)
		if !o.Preview {
			e.scrollEnds(c)
			e.findBox(c)
		}
	})
	if !o.Preview && !e.ReadOnly {
		e.popups(c, surface, o)
		e.wikiMenu(c, surface)
		e.completeMenu(c, surface)
		e.headerPopups(c, surface)
	}
	if !o.Preview {
		e.imagePreview(c)
		e.mermaidPreview(c)
		e.cropView(c)
	}
	e.wikiPreview(c, surface, o.PreviewWiki)
	e.footnotePreview(c, surface)
	return pane
}

// footerTop is where the host's footer goes: below the last block, and
// the starter when it shows.
func (e *Editor) footerTop() float32 {
	top := e.contentEnd + 40
	if e.laidBlank {
		top += starterRoom
	}
	return top
}

// surfaceBounds returns the writing surface's window-space bounds adjusted for
// the current frame's scroll offset, avoiding a one-frame lag
// when popovers open or reposition on the same frame the editor scrolls.
func (e *Editor) surfaceBounds(surface ui.Element) ui.Rect {
	b := surface.Bounds()
	if e.scrollBounds.H > 0 {
		sy := min(max(0, e.Scroll.Y), e.outlineState.scrollMax)
		b.X = e.scrollBounds.X
		b.Y = e.scrollBounds.Y - sy
		if b.W == 0 {
			b.W = e.width
		}
	}
	return b
}

func clampPageZoom(z float32) float32 {
	if math.IsNaN(float64(z)) || math.IsInf(float64(z), 0) || z <= 0 {
		return 1
	}
	if z < 0.5 {
		return 0.5
	}
	if z > 2.0 {
		return 2.0
	}
	return float32(math.Round(float64(z)*100)) / 100
}

func (e *Editor) zoomFactor() float32 {
	if e.printing || e.mapTablePreview || e.pageZoom <= 0 {
		return 1
	}
	return clampPageZoom(e.pageZoom)
}

// HasZoomModal reports whether an overlay or active embedded surface with its
// own zoom controls (image lightbox, Mermaid viewer, or interactive embedded
// PDF/book/whiteboard) is open.
func (e *Editor) HasZoomModal() bool {
	return e.imageViewer.open || e.mermaidViewer.open
}

func (e *Editor) layout(o Options) {
	e.collectNotes()
	e.historyHighlights = o.HighlightBlocks
	e.readingSize, e.readingLine, e.fontFamily = o.FontSize, o.LineHeight, o.FontFamily
	e.fontWeight = o.FontWeight
	e.pageZoom = clampPageZoom(o.Zoom)
	z := e.zoomFactor()
	defer func() { e.laidInline = e.inlineEditing }()
	pageKey := layoutPageKey{
		has:          true,
		zoom:         z,
		fullWidth:    o.FullWidth,
		page:         e.page,
		fontSize:     o.FontSize,
		lineHeight:   o.LineHeight,
		fontFamily:   o.FontFamily,
		fontWeight:   o.FontWeight,
		column:       o.Column,
		noteKey:      e.noteKey(),
		codeNoWrap:   e.codeNoWrap,
		noWideTables: e.noWideTables,
	}
	e.openFoldAtCaret()
	finishResize := e.resizePending && (!o.Resizing || e.resizeBatch)
	refreshResize := e.resizePending && e.resizeScroll != e.Scroll.Y
	zoomChanged := e.laidPage.has && e.laidPage.zoom != pageKey.zoom
	anchor := resizeAnchor{}
	if e.resizePending || o.Resizing || zoomChanged {
		anchor = e.resizeAnchor()
	}
	pageSame := sameLayoutPageKey(e.laidPage, pageKey)
	findKey := ""
	if e.find.open {
		findKey = e.find.query
	}
	fmKey := e.frontmatterLayoutState(o)
	same := e.laidFM == fmKey && !finishResize && !refreshResize && e.ready && e.width == o.Width && e.cacheTheme == *o.Theme && pageSame && e.laidMath == e.mathEditing && e.laidMermaid == e.mermaidEditing && e.laidHTML == e.htmlEditing && e.laidFindKey == findKey && e.laidInline == e.inlineEditing && e.laidProps == e.propsKey()
	if same && e.cacheRevision == e.Revision() {
		return
	}
	if same && e.relayoutText(o) {
		e.cacheRevision = e.Revision()
		return
	}
	if e.cacheTheme != *o.Theme || !pageSame {
		clear(e.cache)
		clear(e.heightHints)
		clear(e.mathGlyphs)
		clear(e.maths)
		clear(e.tableWidths)
		clear(e.mermaidLayouts)
		clear(e.mermaids)
		clear(e.htmls)
		clear(e.codeLex)
		pageKey.page = clonePage(e.page)
	} else {
		pageKey.page = e.laidPage.page
	}
	wasReady := e.ready
	if !e.ready {
		e.Engine.InvalidateIndex()
	}
	inputs := &e.layoutInputs
	inputs.refresh(e.Doc, e.Revision(), e.ready)
	e.resizePending = false
	e.resizeScroll = e.Scroll.Y
	e.ready, e.width, e.cacheRevision, e.cacheTheme, e.laidPage = true, o.Width, e.Revision(), *o.Theme, pageKey
	e.laidMath = e.mathEditing
	e.laidMermaid = e.mermaidEditing
	e.laidHTML = e.htmlEditing
	e.laidFindKey = findKey
	e.laidFM = fmKey
	e.laidProps = e.propsKey()
	// The text column is 820 wide unless the reader picked another, or
	// spans the page with only its margins (FullColumn).
	col := o.Column
	if o.FullWidth {
		col = FullColumn
	} else if col != FullColumn && z > 1 {
		col = columnWidth(col) * z
	}
	e.column = pageColumn(o.Width, col)
	e.padding, e.rightPadding = pagePadding(o.Width, e.column, e.printing)
	width := e.bodyWidth()
	clear(e.rows)
	clear(e.decorations)
	clear(e.handles)
	clear(e.resizers)
	e.rows = e.rows[:0]
	e.decorations = e.decorations[:0]
	e.handles = e.handles[:0]
	e.resizers = e.resizers[:0]
	hidden, foldable := inputs.hidden, inputs.foldable
	// A nested table can expose leaves after the previous layout's cached index.
	// Refresh once on a miss before building row geometry from that index.
	reindexed := !wasReady
	leafOf := func(id string) document.Leaf {
		if leaf, ok := e.Engine.LeafByID(id); ok {
			return leaf
		}
		if !reindexed {
			reindexed = true
			e.Engine.InvalidateIndex()
			if leaf, ok := e.Engine.LeafByID(id); ok {
				return leaf
			}
		}
		return document.Leaf{}
	}
	blockLayout := e.blockLayouter(o, leafOf, hidden, false)
	y := e.layoutHeader(o)
	anchorPlaced := false
	e.outline = e.outline[:0]
	e.foldButtons = e.foldButtons[:0]
	e.handleEnds = e.handleEnds[:0]
	wantLazyY := e.shouldVirtualize()
	// Reserve geometry once when a long document first enters virtual layout.
	if cap(e.rows) == 0 && wantLazyY && len(hidden) == 0 {
		e.rows = make([]row, 0, e.Engine.LeafCount())
	}
	for i, b := range e.Doc.Blocks {
		if hidden[b.ID] != "" {
			continue
		}
		if e.printing && b.Kind == "raw" && isHTMLCommentBlock(b.Text()) {
			continue
		}
		start := len(e.rows)
		if b.ID == anchor.id && len(b.Children) == 0 {
			// Place a top-level reading anchor before shaping the viewport.
			// Otherwise a large width change first shapes around the old
			// absolute offset and needs another whole layout after restoring it.
			e.Scroll.Y = max(0, y+anchor.offset)
			anchorPlaced = true
		}
		bx, bw := e.padding, width
		if b.Kind == "table" {
			// A wide table may use the page's margins (tableSpan).
			bx, bw = e.tableSpan(b, o.Width, width)
		}
		h := blockLayout(b, bx, y, bw)
		if b.ID == anchor.id && anchorPlaced {
			e.Scroll.Y = max(0, y+min(anchor.offset, max(0, h-1)))
		}
		// The handle sits beside the block's first line.
		hy := y + 2
		if start < len(e.rows) && e.rows[start].layout != nil {
			r := e.rows[start]
			c := r.layout.Caret(0)
			hy = r.y + c.Y + max(c.H, 20)/2 - 12
		}
		hx := e.padding - 30
		if b.Kind == "table" {
			// A table's handle sits left of its column bar, clear of the
			// row bar.
			hx, hy = bx-48, y+22-21
		}
		if foldable[b.ID] {
			// The fold triangle sits just left of the block, 20
			// left of the text; the handle further out.
			fx := e.padding - 22
			tri := float32(16)
			if isList(b.Kind) {
				fx += float32(b.Indent) * 24 * z
			}
			if b.Kind == "toggle" {
				// A toggle's triangle is its marker, always shown.
				fx = e.padding + float32(b.Indent)*20*z - z
				tri = 16 * z
			}
			e.foldButtons = append(e.foldButtons, foldButton{id: b.ID, rect: ui.Rect{X: fx, Y: hy + 12 - tri/2, W: tri, H: tri}, folded: b.Folded, always: b.Kind == "toggle"})
			if fx-hx < 26 {
				hx = fx - 28
			}
		}
		if b.Kind == "heading" && b.Text() != "" {
			e.outline = append(e.outline, outlineItem{b.ID, b.Text(), b.Level, y, 0})
		}
		e.handles = append(e.handles, blockHandle{
			id:    b.ID,
			index: i,
			rect:  ui.Rect{X: hx, Y: hy, W: 24, H: 24},
			top:   y,
		})
		if wantLazyY {
			e.handleEnds = append(e.handleEnds, blockSliceEnd{
				rowEnd:  len(e.rows),
				decEnd:  len(e.decorations),
				resEnd:  len(e.resizers),
				foldEnd: len(e.foldButtons),
				outEnd:  len(e.outline),
			})
		}
		y += h
	}
	if e.handleIDs == nil {
		e.handleIDs = make(map[string]int, len(e.handles))
	}
	clear(e.handleIDs)
	for i, h := range e.handles {
		e.handleIDs[h.id] = i
	}
	if e.decorationIDs == nil {
		e.decorationIDs = make(map[string]int, len(e.decorations))
	}
	clear(e.decorationIDs)
	for i, d := range e.decorations {
		e.decorationIDs[d.id] = i
	}
	if e.rowIDs == nil {
		e.rowIDs = make(map[string]int, len(e.rows))
	}
	clear(e.rowIDs)
	e.noteSectionRows = nil
	for i, r := range e.rows {
		e.rowIDs[r.leaf.Block.ID] = i
		if r.noteSection != nil {
			e.noteSectionRows = append(e.noteSectionRows, i)
		}
	}
	// Section caches are keyed by layout width; drop entries no row uses so a
	// window resize does not keep one hidden child editor per width.
	e.pruneNoteSections()
	for id := range e.cache {
		if _, ok := e.rowIDs[id]; !ok {
			delete(e.cache, id)
		}
	}
	if len(e.heightHints) > len(e.rows)+cacheTrimHysteresis {
		for id := range e.heightHints {
			if _, hasDec := e.decorationIDs[id]; !hasDec && !e.Engine.HasLeaf(id) {
				delete(e.heightHints, id)
			}
		}
	}
	e.hasLazyY = wantLazyY
	if e.hasLazyY {
		e.rowYOff.reset(len(e.rows))
		e.decYOff.reset(len(e.decorations))
		e.handleYOff.reset(len(e.handles))
		e.foldYOff.reset(len(e.foldButtons))
		e.resizerYOff.reset(len(e.resizers))
		e.outlineYOff.reset(len(e.outline))
	} else {
		e.rowYOff.reset(0)
		e.decYOff.reset(0)
		e.handleYOff.reset(0)
		e.foldYOff.reset(0)
		e.resizerYOff.reset(0)
		e.outlineYOff.reset(0)
	}
	e.rowSpace.reset(len(e.rows), func(i int) ui.Rect { return e.indexedRow(i).rect })
	e.decorationSpace.reset(len(e.decorations), func(i int) ui.Rect { return e.indexedDecoration(i).rect })
	e.restoreResizeAnchor(anchor)
	if anchorPlaced {
		e.resizeScroll = e.Scroll.Y
	}
	e.contentEnd = y
	e.height = y + pageBottom
	e.laidBlank = e.Blank()
	if e.laidBlank {
		e.height += starterRoom
	}
}

func (e *Editor) layoutOptions() Options {
	return Options{
		Theme:           &e.cacheTheme,
		Page:            e.page,
		Width:           e.width,
		FontSize:        e.readingSize,
		LineHeight:      e.readingLine,
		FontFamily:      e.fontFamily,
		FontWeight:      e.fontWeight,
		Column:          e.laidPage.column,
		CodeNoWrap:      e.codeNoWrap,
		LoadImage:       e.loadImage,
		RetryImage:      e.retryImage,
		ProbeImage:      e.probeImage,
		LoadNoteSection: e.loadNoteSection, OpenNoteSection: e.openNoteSection,
		Zoom:             e.pageZoom,
	}
}

func (e *Editor) blockLayouter(o Options, leafOf func(string) document.Leaf, hidden map[string]string, forceShape bool) func(*document.Block, float32, float32, float32) float32 {
	// counters numbers the items of numbered lists by indent; any other
	// block ends the list.
	var counters []int
	header := false
	// cellTop is where the table row being laid out starts. Cells are laid
	// out at y 0 and moved afterwards, so resize deferral needs the real
	// position to tell whether a cell is on screen.
	cellTop := float32(0)
	virtualize := !forceShape && e.shouldVirtualize()
	var winTop, winBottom float32
	var caretID, anchorID, revealID, caretOwner, anchorOwner, revealOwner string
	if virtualize {
		winTop, winBottom = e.virtualWindow()
		caretID, anchorID, revealID, caretOwner, anchorOwner, revealOwner = e.activeBlockOwners()
	}
	caretLeaf := e.Engine.LeafAt(e.Caret)
	var blockLayout func(*document.Block, float32, float32, float32) float32
	blockLayout = func(b *document.Block, x, y, w float32) float32 {
		if e.printing && b.Kind == "raw" && isHTMLCommentBlock(b.Text()) {
			return 0
		}
		if b.Kind == "columns" {
			return e.layoutColumns(b, x, y, w, hidden, blockLayout)
		}
		if b.Kind == "table" {
			tableActive := virtualize && (b.ID == e.dragID || b.ID == caretOwner || b.ID == anchorOwner || b.ID == revealOwner)
			counters = nil
			return e.layoutTable(b, x, y, w, virtualize && !tableActive, winTop, winBottom, leafOf, &cellTop, &header, blockLayout)
		}
		// A quote's Indent is its nesting, drawn as bars (blockMetrics).
		if b.Kind != "bullet" && b.Kind != "numbered" && b.Kind != "task" && b.Kind != "toggle" && b.Kind != "quote" && b.Indent > 0 {
			indent := min(float32(b.Indent)*20, max(0, w-80))
			x += indent
			w -= indent
		}
		m := e.blockMetrics(b, w, header)
		font := m.font
		left, top, bottom, gap, shapeWidth := m.left, m.top, m.bottom, m.gap, m.shapeWidth
		number := 0
		switch b.Kind {
		case "bullet", "task":
			counters = counters[:min(len(counters), b.Indent)]
		case "numbered":
			counters = counters[:min(len(counters), b.Indent+1)]
			for len(counters) <= b.Indent {
				counters = append(counters, 0)
			}
			if b.Start > 0 {
				counters[b.Indent] = b.Start - 1
			}
			counters[b.Indent]++
			number = counters[b.Indent]
			if e.mapListNumber > 0 {
				number = e.mapListNumber
			}
		default:
			counters = nil
		}
		leaf := leafOf(b.ID)
		if leaf.Block == nil {
			return 0
		}
		key := e.blockShapeKey(b, font, header)
		cached, ok := e.cache[b.ID]
		sameShape := ok && cached.key == key && slices.Equal(cached.runs, b.Runs)
		active := virtualize && (b.ID == caretID || b.ID == anchorID || b.ID == revealID || b.ID == e.dragID || b.ID == e.mathEditing || b.ID == e.mermaidEditing || b.ID == e.htmlEditing || strings.HasPrefix(e.inlineEditing, b.ID+":"))
		deferShape := virtualize && !active && leaf.Owner == b.ID && canDeferKind(b.Kind)

		var laid *textLayout
		var h float32
		if sameShape {
			if cached.width == shapeWidth {
				cached.lastUsed = e.nextCacheClock()
				e.cache[b.ID] = cached
				laid = cached.layout
			} else if deferShape {
				_, oldHeight := cached.layout.Size()
				offscreen := y+top+oldHeight+bottom < winTop || y > winBottom
				if offscreen {
					if o.Resizing {
						e.resizePending = true
						laid = cached.layout
					} else {
						delete(e.cache, b.ID)
					}
				}
			} else {
				_, oldHeight := cached.layout.Size()
				if e.deferResizeShape(o, cellTop+y, oldHeight+top+bottom) {
					e.resizePending = true
					laid = cached.layout
				}
			}
		}
		if laid == nil && deferShape {
			fit := e.fitCode(b, e.estimateBlockHeight(b, font, e.hintWidthFor(b, shapeWidth)), font)
			estH := fit.textH
			bottom += fit.lane
			total := top + max(estH, font.Size*font.LineHeight) + bottom
			if b.Kind == "math" || isMermaidBlock(b) {
				total = estH
			}
			// An HTML block at rest measured once stands as it showed.
			if hint, ok := e.heightHints[b.ID]; b.Kind == "raw" && b.ID != e.htmlEditing && ok && hint.exact && hint.width == e.hintWidthFor(b, shapeWidth) {
				total = estH
			}
			if y+total < winTop || y > winBottom {
				if ok {
					delete(e.cache, b.ID)
				}
				row := row{leafRevision: e.Revision(), leaf: leaf, rect: ui.Rect{X: x, Y: y, W: w, H: total}, x: x + left, y: y + top, number: number, size: font.Size, tableHeader: header}
				if b.Kind == "math" {
					row.mathHidden = true
				} else if isMermaidBlock(b) {
					row.mermaidHidden = true
				}
				e.rows = append(e.rows, row)
				if b.Kind == "code" || b.Kind == "raw" || b.Kind == "math" || b.Kind == "quote" || b.Kind == "callout" {
					d := decoration{kind: b.Kind, id: b.ID, ownerID: leaf.Owner, rect: ui.Rect{X: x, Y: y, W: w, H: total - gap}}
					if isMermaidBlock(b) {
						d.kind, d.label, d.id, d.mermaidHidden = "mermaid", b.Language, b.ID, true
					} else if b.Kind == "code" {
						d.label, d.id = b.Language, b.ID
						fit.mark(&d, b)
					} else if b.Kind == "raw" && isHTMLCommentBlock(b.Text()) {
						d.label = i18n.T("HTML 注释")
					}
					if b.Kind == "callout" {
						d.tone, d.id, d.label = b.Color, b.ID, b.Emoji
					}
					e.decorations = append(e.decorations, d)
				}
				return total
			}
		}
		if laid == nil {
			cached = e.shapeBlock(b, key, shapeWidth, o.Theme)
			e.cache[b.ID] = cached
			laid = cached.layout
		}
		_, h = laid.Size()
		h = max(h, font.Size*font.LineHeight)
		fullH := h
		if caretLeaf.Block.ID == b.ID {
			e.openCodeAtCaret(b, laid, e.Caret-leaf.Start, font)
		}
		fit := e.fitCode(b, h, font)
		h = fit.textH
		bottom += fit.lane
		total := top + h + bottom
		row := row{leafRevision: e.Revision(), leaf: leaf, layout: laid, rect: ui.Rect{X: x, Y: y, W: w, H: total}, x: x + left, y: y + top, number: number, size: font.Size, tableHeader: header, foldH: fit.foldH}
		if isDatabaseBlock(b) {
			total = e.layoutDatabaseBlock(&row, o, gap)
		} else if isNoteSectionEmbed(b) {
			total = e.layoutNoteSection(&row, o, gap)
		} else if b.Kind == "image" {
			total = e.layoutImage(&row, o)
		}
		if b.Kind == "rule" {
			total = 25 + gap
			row.rect.H = total
		}
		if b.Kind == "math" {
			total = e.mathRow(&row, h)
			row.rect.H = total
		}
		if b.Kind == "raw" {
			if t := e.htmlRow(&row, o); t > 0 {
				total = t + gap
				row.rect.H = total
			}
		}
		var mermaidWellOff float32
		if isMermaidBlock(b) {
			total, mermaidWellOff = e.mermaidRow(&row, h, gap)
			row.rect.H = total
		}
		if virtualize && leaf.Owner == b.ID && canDeferKind(b.Kind) {
			hintH := fullH
			if b.Kind == "math" || isMermaidBlock(b) || row.html != nil {
				hintH = total
			}
			e.recordExactHeight(b.ID, e.hintWidthFor(b, shapeWidth), hintH, font, b.Runs)
		}
		e.rows = append(e.rows, row)
		// An HTML block at rest has no code box: it shows as its HTML.
		if b.Kind == "code" || b.Kind == "raw" && row.html == nil || b.Kind == "math" || b.Kind == "quote" || b.Kind == "callout" || b.Kind == "rule" {
			d := decoration{kind: b.Kind, id: b.ID, ownerID: leaf.Owner, rect: ui.Rect{X: x, Y: y, W: w, H: total - gap}}
			if isMermaidBlock(b) {
				d.kind, d.label, d.id = "mermaid", b.Language, b.ID
				d.mermaidHidden, d.mermaidWellOff = row.mermaidHidden, mermaidWellOff
			} else if b.Kind == "code" {
				d.label, d.id = b.Language, b.ID
				fit.mark(&d, b)
			} else if b.Kind == "raw" && isHTMLCommentBlock(b.Text()) {
				d.label = i18n.T("HTML 注释")
			}
			if b.Kind == "callout" {
				d.tone, d.id, d.label = b.Color, b.ID, b.Emoji
			}
			if b.Kind == "quote" {
				d.depth = min(b.Indent, 6)
			}
			e.decorations = append(e.decorations, d)
		}
		return total
	}
	return blockLayout
}

// indexedRow resolves absolute text offsets only when a row is used. Geometry
// and shaping stay cached, so text edits need not rewrite every later row.
func (e *Editor) indexedRow(i int) *row {
	r := &e.rows[i]
	if e.hasLazyY {
		if off := e.rowYOff.query64(i); off != r.yApplied {
			dy := float32(off - r.yApplied)
			r.rect.Y += dy
			r.y += dy
			if f := r.picture; f != nil {
				f.bounds.Y += dy
				for k := range f.actions {
					f.actions[k].bounds.Y += dy
				}
			}
			if r.dbRect.W > 0 {
				r.dbRect.Y += dy
			}
			r.yApplied = off
		}
	}
	if r.leafRevision != e.Revision() {
		if leaf, ok := e.Engine.LeafByID(r.leaf.Block.ID); ok {
			r.leaf = leaf
		}
		r.leafRevision = e.Revision()
	}
	return r
}
func (e *Editor) rowIndexAt(at int) int {
	if len(e.rows) == 0 {
		return -1
	}
	leaf := e.Engine.LeafAt(at)
	if i, ok := e.rowIDs[leaf.Block.ID]; ok {
		return i
	}
	// A folded leaf has no row: retain the previous next-visible-row behavior.
	i := sort.Search(len(e.rows), func(i int) bool { return at <= e.indexedRow(i).leaf.End })
	return min(i, len(e.rows)-1)
}

func (e *Editor) rowAt(at int) *row {
	i := e.rowIndexAt(at)
	if i < 0 {
		return nil
	}
	return e.indexedRow(i)
}

func (e *Editor) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	idx := e.rowIndexAt(r.Start)
	if idx < 0 {
		return ui.Rect{}, r, false
	}
	row := e.ensureRow(idx)
	local := max(0, min(r.Start-row.leaf.Start, row.leaf.End-row.leaf.Start))
	if row.picture != nil && !e.captionVisible(row.leaf.Block) {
		rect := row.picture.bounds
		rect.H = min(26, rect.H)
		return rect, ui.TextInputRange{Start: row.leaf.Start, End: row.leaf.Start}, true
	}
	if row.mermaidHidden && row.mermaid != nil {
		mw := row.mermaid.W * row.mermaidScale
		rect := ui.Rect{X: row.rect.X + (row.rect.W-mw)/2, Y: row.rect.Y + row.mermaidTop, W: 2, H: 20}
		return rect, ui.TextInputRange{Start: row.leaf.Start, End: row.leaf.Start}, true
	}
	if row.dbEmbed {
		rect := ui.Rect{X: row.dbRect.X, Y: row.dbRect.Y, W: 2, H: 20}
		return rect, ui.TextInputRange{Start: row.leaf.Start, End: row.leaf.Start}, true
	}
	rect := row.layout.Caret(local)
	rect.X += row.x
	rect.Y += row.y
	rect.H = max(20, rect.H)
	if _, _, availW, _, scrollX, noWrap := e.codeScrollFor(*row); noWrap {
		rect.X = min(max(row.x, rect.X-scrollX), row.x+availW)
	}
	return rect, ui.TextInputRange{Start: row.leaf.Start + local, End: row.leaf.Start + local}, true
}
func (e *Editor) IndexForPoint(point ui.Point) (int, bool) {
	if len(e.rows) == 0 {
		return 0, false
	}
	best := e.ensureRow(e.rowSpace.nearest(point))
	if (best.picture != nil && !e.captionVisible(best.leaf.Block)) || best.mermaidHidden || best.dbEmbed {
		return best.leaf.Start, true
	}
	px := point.X - best.x
	if _, _, _, _, scrollX, noWrap := e.codeScrollFor(*best); noWrap {
		px += scrollX
	}
	return best.leaf.Start + best.layout.IndexAt(ui.Point{X: px, Y: point.Y - best.y}), true
}

func (e *Editor) decorationOffset(d decoration) (dx, dy float32) {
	if e.printing || e.reduceMotion {
		return 0, 0
	}
	dy = e.ownerVisualDY(d.ownerID)
	if d.id != "" {
		if ind, ok := e.motion.indents[d.id]; ok {
			dx += ind.dx
		}
	}
	if d.kind == "cell" && d.ownerID != "" {
		dy += e.tableRowVisualDY(d.ownerID, d.rowIdx)
		if e.tableDrag.active && e.tableDrag.id == d.ownerID && e.tableDrag.from == d.rowIdx {
			dy += e.tableDrag.y - e.tableDrag.startY
		}
		dx += e.tableColVisualDX(d.ownerID, d.colIdx)
		if e.tableColDrag.active && e.tableColDrag.id == d.ownerID && e.tableColDrag.from == d.colIdx {
			dx += e.tableColDrag.x - e.tableColDrag.startX
		}
	}
	return dx, dy
}

func (e *Editor) scrollContentHeight(hasFooter bool) float32 {
	height := e.height
	if hasFooter {
		height = max(height, e.footerTop()+e.footerH+pageBottom)
	}
	if e.typewriter {
		// Room for the last line to come to the middle.
		height += e.viewport / 2
	}
	// The trailing space has no ink. Whole-DIP bounds keep full and
	// incremental layouts from clamping scroll at different float tails.
	return float32(math.Round(float64(height)))
}

func (e *Editor) paint(p *ui.Painter, bounds ui.Rect, t *ui.Theme, caret bool) {
	if !e.printing {
		e.stepMotion(p.Now())
	}
	offset := func(r ui.Rect) ui.Rect { r.X += bounds.X; r.Y += bounds.Y; return r }
	e.paintHeader(p, bounds)
	plan := e.currentDragPlan()
	if !e.printing {
		rowSlack := float32(40)
		if e.motion.moving || plan.active || e.tableDrag.active || e.tableColDrag.active {
			rowSlack = 200
		}
		e.ensureVisibleShaped(rowSlack, t)
	}
	if plan.active && !e.printing {
		slot := ui.Rect{
			X: bounds.X + e.padding,
			Y: bounds.Y + plan.slotY,
			W: max(48, e.bodyWidth()),
			H: max(24, plan.slotH-8),
		}
		p.Fill(slot, t.Accent.Alpha(0.055), 8)
		p.StrokeDashed(slot, t.Accent.Alpha(0.65), 8, 1.25)
	}
	decSlack := float32(1)
	if e.motion.moving || plan.active || e.tableDrag.active || e.tableColDrag.active {
		decSlack = 160
	}
	paintDecorationPass := func(draggedOnly bool) {
		for i := range e.visibleDecorations(decSlack) {
			d := *e.indexedDecoration(i)
			if d.rect.Y+d.rect.H < e.Scroll.Y-decSlack || d.rect.Y > e.Scroll.Y+e.viewport+decSlack {
				continue
			}
			if plan.active && e.isDraggedOwner(d.ownerID, plan) != draggedOnly {
				continue
			}
			ddx, ddy := e.decorationOffset(d)
			r := d.rect
			r.X += bounds.X + ddx
			r.Y += bounds.Y + ddy
			switch d.kind {
			case "column":
				if !e.printing {
					e.paintColumn(p, r, d)
				}
			case "code", "raw":
				pg := e.page
				border := pg.CodeBorder
				// Hover leaves the box as it is; only the language menu
				// open over it marks it.
				if d.kind == "code" && e.langOpen && e.langID == d.id {
					border = pg.CodeHover
				}
				p.Fill(r, pg.CodeFill, 8)
				p.Stroke(r, border, 8, 1)
				if d.kind == "code" {
					lb := languageButton(d)
					lb.X += bounds.X + ddx
					lb.Y += bounds.Y + ddy
					e.paintLanguage(p, lb, d, t)
					e.paintLineNumbers(p, ui.Rect{X: bounds.X + ddx, Y: bounds.Y + ddy, W: bounds.W, H: bounds.H}, d)
				} else if d.label != "" {
					lw, _ := p.MeasureText(0, ui.Span{Text: d.label, Font: "system-ui", Size: 11})
					p.Text(r.X+r.W-lw-14, r.Y+10, d.label, 11, pg.Caption)
				}
			case "mermaid":
				e.paintMermaidDecoration(p, bounds, d, ddx, ddy, t)
			case "callout":
				look := e.page.Callouts[d.tone]
				if !e.printing && !e.reduceMotion && e.motion.callouts != nil {
					if cm, ok := e.motion.callouts[d.id]; ok {
						look = Callout{Fill: cm.fill, Border: cm.border, Icon: cm.icon}
					}
				}
				p.Fill(r, look.Fill, 8)
				p.Stroke(r, look.Border, 8, 1)
				icon := e.calloutIconBox(d)
				icon.X += bounds.X + ddx
				icon.Y += bounds.Y + ddy
				if d.id == e.colorID && e.colorOpen || e.hovered(e.calloutIconBox(d), 0) {
					p.Fill(icon, e.page.Hover, 4)
				}
				cz := e.zoomFactor()
				if d.label != "" {
					span := ui.Span{Text: d.label, Size: 18 * cz}
					w, h := p.MeasureText(0, span)
					p.RichText(icon.X+(icon.W-w)/2, icon.Y+(icon.H-h)/2, 0, span)
				} else {
					p.Icon(calloutIcon(d.tone), ui.Rect{X: icon.X + 3*cz, Y: icon.Y + 3*cz, W: 18 * cz, H: 18 * cz}, look.Icon)
				}
			case "quote":
				for k := 0; k <= d.depth; k++ {
					p.Fill(ui.Rect{X: r.X + float32(k)*14, Y: r.Y, W: 2, H: r.H}, e.page.QuoteBar, 1)
				}
			case "rule":
				p.Line(r.X, r.Y+12.5, r.X+r.W, r.Y+12.5, 1, e.page.Rule)
			case "cell":
				tb := d.table
				tb.X += bounds.X
				tb.Y += bounds.Y + e.ownerVisualDY(d.ownerID)
				if d.header {
					p.Clip(tb, 8, func() { p.Fill(r, e.page.TableHeader, 0) })
				}
				if fill, ok := e.page.CellFills[d.tone]; ok {
					p.Clip(tb, 8, func() { p.Fill(r, fill, 0) })
				}
			case "table":
				p.Stroke(r, e.page.TableLine, 8, 1)
			}
		}
		for i := range e.visibleDecorations(decSlack) {
			d := *e.indexedDecoration(i)
			if d.kind != "cell" || d.rect.Y+d.rect.H < e.Scroll.Y-decSlack || d.rect.Y > e.Scroll.Y+e.viewport+decSlack {
				continue
			}
			if plan.active && e.isDraggedOwner(d.ownerID, plan) != draggedOnly {
				continue
			}
			ddx, ddy := e.decorationOffset(d)
			r := d.rect
			r.X += bounds.X + ddx
			r.Y += bounds.Y + ddy
			if d.right {
				p.Line(r.X+r.W, r.Y, r.X+r.W, r.Y+r.H, 1, e.page.TableLine)
			}
			if d.below {
				p.Line(r.X, r.Y+r.H, r.X+r.W, r.Y+r.H, 1, e.page.TableLine)
			}
		}
	}
	paintDecorationPass(false)
	for i := range e.visibleRows(40) {
		r := e.indexedRow(i)
		b := r.leaf.Block
		if b != nil && document.AllowsBlockBackground(b.Kind) && b.Background != "" {
			rect := offset(r.rect)
			p.Fill(rect, e.page.CellFills[b.Background], 4)
		}
	}
	if !e.printing && len(e.historyHighlights) > 0 {
		for i := range e.visibleRows(1) {
			r := e.ensureRow(i)
			if e.historyHighlights[r.leaf.Block.ID] || e.historyHighlights[r.leaf.Owner] {
				rect := offset(r.rect)
				p.Fill(rect, t.Accent.Alpha(0.09), 3)
				p.Fill(ui.Rect{X: rect.X - 5, Y: rect.Y, W: 3, H: rect.H}, t.Accent.Alpha(0.7), 1)
			}
		}
	}
	e.paintBlockSelection(p, bounds, t)
	if !e.printing {
		e.paintHoverControls(p, bounds, t)
		e.paintGap(p, bounds, t)
		e.paintTables(p, bounds)
		e.paintColumnsResizers(p, bounds)
		e.paintMatches(p, bounds)
		e.paintFlash(p, bounds)
	}
	e.openReveal.order = nil
	selection := e.Selection().Range
	rowSlack := float32(40)
	if e.motion.moving || plan.active || e.tableDrag.active || e.tableColDrag.active {
		rowSlack = 200
	}
	paintRowPass := func(draggedOnly bool) {
		for i := range e.visibleRows(rowSlack) {
			r := *e.indexedRow(i)
			if r.rect.Y+r.rect.H < e.Scroll.Y-rowSlack || r.rect.Y > e.Scroll.Y+e.viewport+rowSlack {
				continue
			}
			if plan.active && e.isDraggedOwner(r.leaf.Owner, plan) != draggedOnly {
				continue
			}
			if r.layout == nil {
				if !e.printing {
					p.AnimationFrame()
				}
				continue
			}
			dx, dy := e.visualOffset(r)
			if e.paintNoteSection(p, bounds, r, t) {
				continue
			}
			if r.picture != nil {
				e.paintImage(p, bounds, r, t)
				if !e.captionVisible(r.leaf.Block) {
					continue
				}
			}
			e.paintMarker(p, bounds, r, t)
			paintRowBody := func(scrollX float32) {
				shiftedBounds := ui.Rect{X: bounds.X + dx - scrollX, Y: bounds.Y + dy, W: bounds.W, H: bounds.H}
				if e.focused && len(e.blocks.ids) == 0 && selection.End > r.leaf.Start && selection.Start < r.leaf.End && e.inlineMath.blockID != r.leaf.Block.ID {
					if r.mathHidden && r.math != nil {
						w, h := r.math.W*r.mathScale, (r.math.Ascent+r.math.Descent)*r.mathScale
						p.Fill(ui.Rect{X: bounds.X + r.rect.X + dx + (r.rect.W-w)/2 - 3, Y: bounds.Y + r.rect.Y + dy + r.mathTop - 2, W: w + 6, H: h + 4}, t.Selection, 3)
					} else if r.mermaidHidden && r.mermaid != nil {
						mw, mh := r.mermaid.W*r.mermaidScale, r.mermaid.H*r.mermaidScale
						p.Fill(ui.Rect{X: bounds.X + r.rect.X + dx + (r.rect.W-mw)/2 - 3, Y: bounds.Y + r.rect.Y + dy + r.mermaidTop - 2, W: mw + 6, H: mh + 4}, t.Selection, 4)
					} else if !r.dbEmbed {
						local := ui.TextInputRange{Start: max(0, selection.Start-r.leaf.Start), End: min(r.leaf.End, selection.End) - r.leaf.Start}
						for _, rect := range r.layout.SelectionRects(local) {
							rect.X += bounds.X + r.x + dx - scrollX - 1.5
							rect.Y += bounds.Y + r.y + dy
							rect.W += 3
							p.Fill(rect, t.Selection, 3.5)
						}
					}
				}
				if e.paintMath(p, bounds, r, t) {
					return
				}
				if r.html != nil {
					hx, hy := bounds.X+r.rect.X+dx, bounds.Y+r.rect.Y+dy+r.htmlTop
					e.paintHTML(p, r.html, hx, hy, t)
					return
				}
				if e.paintMermaid(p, bounds, r, t) {
					return
				}
				if e.paintDatabaseRow(p, bounds, r, t) {
					return
				}
				e.paintKeycaps(p, shiftedBounds, r)
				e.paintAnnotations(p, shiftedBounds, r, true)
				textColor := t.Text
				if r.leaf.Block.Kind == "image" && e.imageCaptionID != r.leaf.Block.ID {
					textColor = e.page.Caption
				} else if r.leaf.Block.Kind == "raw" && isHTMLCommentBlock(r.leaf.Block.Text()) {
					textColor = e.page.Caption
				}
				if !e.printing && !e.reduceMotion && e.motion.foldFade != nil {
					if op, ok := e.motion.foldFade[r.leaf.Owner]; ok && op < 1 {
						textColor = textColor.Alpha(float32(textColor.A) / 255 * op)
					}
				}
				p.TextLayout(r.layout.TextLayout, bounds.X+r.x+dx-scrollX, bounds.Y+r.y+dy, textColor)
				e.paintInline(p, bounds, r, t)
				e.paintAnnotations(p, shiftedBounds, r, false)
				if !e.printing {
					e.paintHint(p, bounds, r, t)
				}
				if e.mark != nil && e.mark.End >= r.leaf.Start && e.mark.Start <= r.leaf.End {
					for _, rect := range r.layout.SelectionRects(ui.TextInputRange{Start: max(0, e.mark.Start-r.leaf.Start), End: min(r.leaf.End, e.mark.End) - r.leaf.Start}) {
						p.Line(bounds.X+r.x+dx-scrollX+rect.X, bounds.Y+r.y+dy+rect.Y+rect.H-2, bounds.X+r.x+dx-scrollX+rect.X+rect.W, bounds.Y+r.y+dy+rect.Y+rect.H-2, 1, t.Accent)
					}
				}
			}
			_, clipBox, _, _, scrollX, noWrap := e.codeScrollFor(r)
			if r.foldH > 0 {
				fc := foldClip(r)
				if !noWrap {
					clipBox = fc
				}
				clipBox.H = min(clipBox.H, fc.Y+fc.H-clipBox.Y)
			}
			if noWrap || r.foldH > 0 {
				p.Clip(ui.Rect{X: bounds.X + clipBox.X + dx, Y: bounds.Y + clipBox.Y + dy, W: clipBox.W, H: clipBox.H}, 0, func() {
					paintRowBody(scrollX)
				})
			} else {
				paintRowBody(0)
			}
		}
	}
	paintRowPass(false)
	if !e.printing {
		e.paintCodeFolds(p, bounds, t)
	}
	if plan.active && !e.printing {
		card := ui.Rect{
			X: bounds.X + e.padding - 8,
			Y: bounds.Y + e.indexedHandle(plan.first).top - 4 + plan.floatDY,
			W: max(64, e.bodyWidth()+16),
			H: max(28, plan.slotH-4),
		}
		p.Shadow(card, 10, 0, 8, 24, 0, e.page.MathShadow)
		p.Fill(card, e.page.Popover.Alpha(0.94), 10)
		p.Stroke(card, t.Accent.Alpha(0.45), 10, 1.25)
		paintDecorationPass(true)
		paintRowPass(true)
	}
	e.paintDim(p, bounds, t)
	if e.printing {
		return
	}
	e.paintActivePair(p, bounds, t)
	e.paintReadOnlyNotice(p, bounds, t)
	for i := sort.Search(len(e.foldButtons), func(i int) bool { return e.indexedFold(i).rect.Y+16 >= e.Scroll.Y }); i < len(e.foldButtons) && e.indexedFold(i).rect.Y <= e.Scroll.Y+e.viewport; i++ {
		f := *e.indexedFold(i)
		if !f.folded && !f.always && f.id != e.hoverID {
			continue
		}
		color := e.page.Caption
		if e.hovered(f.rect, 2) {
			color = t.Text
		}
		angle := float32(0)
		if f.folded {
			angle = -90
		}
		if !e.reduceMotion && e.motion.foldAngles != nil {
			if a, ok := e.motion.foldAngles[f.id]; ok {
				angle = a
			}
		}
		fr := offset(f.rect)
		fr.Y += e.ownerVisualDY(f.id)
		switch angle {
		case 0:
			p.Icon(iconTriangleDown, fr, color)
		case -90:
			p.Icon(iconTriangleRight, fr, color)
		default:
			p.Transform(ui.Rotation(angle), fr.X+fr.W/2, fr.Y+fr.H/2, func() {
				p.Icon(iconTriangleDown, fr, color)
			})
		}
	}
	for i := max(0, sort.Search(len(e.handles), func(i int) bool { return e.indexedHandle(i).top > e.Scroll.Y })-1); i < len(e.handles) && e.indexedHandle(i).top <= e.Scroll.Y+e.viewport; i++ {
		h := *e.indexedHandle(i)
		if e.ReadOnly {
			break
		}
		if h.id != e.hoverID && h.id != e.dragID && !(e.menuOpen && e.menuID == h.id) && !(len(e.blocks.ids) > 0 && e.blocks.ids[0] == h.id) {
			continue
		}
		if h.rect.Y < e.Scroll.Y || h.rect.Y > e.Scroll.Y+e.viewport {
			continue
		}
		hdy := e.ownerVisualDY(h.id)
		hr := offset(h.rect)
		hr.Y += hdy
		if h.id == e.dragID || (e.menuOpen && e.menuID == h.id) {
			p.Fill(hr, t.Text.Alpha(.06), 6)
		}
		p.Icon(iconGrip, ui.Rect{X: hr.X + 4, Y: hr.Y + 4, W: 16, H: 16}, t.TextMuted.Alpha(.7))
		if e.dragID == "" {
			pr := offset(h.plus())
			pr.Y += hdy
			p.Icon(iconPlus, ui.Rect{X: pr.X + 4, Y: pr.Y + 4, W: 16, H: 16}, t.TextMuted.Alpha(.7))
		}
	}
	if e.dragID != "" && !plan.active && e.dropIndex >= 0 && e.dropIndex < len(e.handles) {
		y := bounds.Y + e.indexedHandle(e.dropIndex).top - 4
		p.Fill(ui.Rect{X: bounds.X + e.padding, Y: y - 1, W: e.bodyWidth(), H: 2}, t.Accent, 1)
	}
	if e.fileOver >= 0 {
		e.paintFileDropPreview(p, bounds, t)
	}
	if len(e.Doc.Blocks) == 1 && e.Doc.Blocks[0].Kind == "paragraph" && e.Len() == 0 && !e.focused {
		// The starter below says the rest.
		p.Text(bounds.X+e.padding, bounds.Y+e.header.titleTop+4, i18n.T("开始写作"), 16*e.zoomFactor(), t.TextMuted.Alpha(.8))
	}
	inlineCaretDoc, hasInlineCaret := e.paintInlineMathPopover(p, bounds, t)
	caretMoving := false
	if !e.ReadOnly && e.focused && !e.blocks.marqueeArm && !isDatabaseBlock(e.Engine.LeafAt(e.Caret).Block) && len(e.blocks.ids) == 0 && selection.Start == selection.End && (e.Engine.LeafAt(e.Caret).Block.Kind != "image" || e.captionVisible(e.Engine.LeafAt(e.Caret).Block)) {
		var targetDoc ui.Rect
		hasTarget := false
		if hasInlineCaret {
			targetDoc, hasTarget = inlineCaretDoc, true
		} else if r, _, ok := e.BoundsForRange(selection); ok {
			if cr := e.rowAt(selection.Start); cr != nil {
				cdx, cdy := e.visualOffset(*cr)
				r.X += cdx
				r.Y += cdy
			}
			r.W = 1.75
			targetDoc, hasTarget = r, true
		}
		if hasTarget {
			cur, moving := e.stepCaretGlide(p.Now(), targetDoc)
			caretMoving = moving
			if caret || moving {
				cur = offset(cur)
				p.Fill(cur, t.Text, 0.85)
			}
		}
	}
	if e.motion.moving || caretMoving {
		p.AnimationFrame()
	}
}

// paintHoverControls draws the controls a block shows under the pointer:
// a code block's copy button. Tables draw their bars in paintTables.
func (e *Editor) paintHoverControls(p *ui.Painter, bounds ui.Rect, t *ui.Theme) {
	offset := func(r ui.Rect) ui.Rect { r.X += bounds.X; r.Y += bounds.Y; return r }
	// The copied indicator expires even if its code block was scrolled away.
	if i, ok := e.decorationIDs[e.copiedID]; ok {
		if dc := e.indexedDecoration(i); (dc.kind == "code" || dc.kind == "mermaid") && p.Now().Sub(e.copiedAt) < 1500*time.Millisecond {
			p.After(1500*time.Millisecond - p.Now().Sub(e.copiedAt))
		}
	}
	for i := range e.visibleDecorations(1) {
		d := *e.indexedDecoration(i)
		switch {
		case d.kind == "mermaid" && d.id != "":
			e.paintMermaidHover(p, bounds, d, t)
		case d.kind == "code" && d.id != "":
			if idx, ok := e.rowIDs[d.id]; ok {
				barBox, _, availW, contentW, scrollX, noWrap := e.codeScrollFor(*e.indexedRow(idx))
				if noWrap && contentW > availW+1 && (e.hovered(d.rect, 0) || e.codeBarDrag == d.id || scrollX > 0) {
					barBox.X += bounds.X
					barBox.Y += bounds.Y + e.ownerVisualDY(d.ownerID)
					p.Scrollbar(ui.Scrollbar{Box: barBox, Horizontal: true, View: availW, Content: contentW, Offset: scrollX}, ui.ScrollbarState{Dragging: e.codeBarDrag == d.id})
				}
			}
			e.paintCodeWrapButton(p, bounds, d, t)
			copied := d.id == e.copiedID && p.Now().Sub(e.copiedAt) < 1500*time.Millisecond
			if !copied && !e.hovered(d.rect, 0) {
				continue
			}
			if copied {
				p.After(1500*time.Millisecond - p.Now().Sub(e.copiedAt))
			}
			// A flat header button: icon and
			// caption text, a fill only under the pointer.
			r := offset(copyButton(d))
			ddy := e.ownerVisualDY(d.ownerID)
			r.Y += ddy
			if e.hovered(copyButton(d), 0) {
				p.Fill(r, e.page.Hover, 4)
			}
			icon, label := iconCopy, i18n.T("复制")
			fg := e.page.Caption
			scale := float32(1)
			if copied {
				icon, label = iconCheck, i18n.T("已复制")
				fg = t.Accent
				if elapsed := p.Now().Sub(e.copiedAt); elapsed >= 0 && elapsed < 160*time.Millisecond && !e.reduceMotion {
					u := float64(elapsed) / float64(160*time.Millisecond)
					scale = 1 + 0.08*float32(math.Sin(math.Pi*u))
					p.AnimationFrame()
				}
			}
			drawBtn := func() {
				p.Icon(icon, ui.Rect{X: r.X + 4, Y: r.Y + 3, W: 16, H: 16}, fg)
				span := ui.Span{Text: label, Size: 14, Color: fg}
				_, h := p.MeasureText(0, span)
				p.RichText(r.X+24, r.Y+(r.H-h)/2, 0, span)
			}
			if scale != 1 {
				p.Transform(ui.Scaling(scale, scale), r.X+r.W/2, r.Y+r.H/2, drawBtn)
			} else {
				drawBtn()
			}
			if !e.ReadOnly && e.hovered(d.rect, 0) {
				cr := offset(cutButton(d))
				cr.Y += ddy
				if e.hovered(cutButton(d), 0) {
					p.Fill(cr, e.page.Hover, 4)
				}
				p.Icon(iconScissors, ui.Rect{X: cr.X + 4, Y: cr.Y + 3, W: 16, H: 16}, e.page.Caption)
			}
		}
	}
}

// hoverControl runs the hover control under a press, if any.
func (e *Editor) hoverControl(x, y float32) bool {
	if act := e.controlAt(x, y); act != nil {
		return act()
	}
	return false
}

// controlAt is what a press at x, y on a painted control does, or nil: the
// one hit test both the press and the hover cursor ask. A read-only page
// keeps only its code and diagram buttons.
func (e *Editor) controlAt(x, y float32) func() bool {
	if e.ReadOnly {
		return e.readOnlyControlAt(x, y)
	}
	in := func(r ui.Rect) bool { return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H }
	fs, fe := e.visibleFoldRange(y-24, y+24)
	for i := fs; i < fe; i++ {
		f := *e.indexedFold(i)
		if (f.folded || f.always || f.id == e.hoverID) && in(ui.Rect{X: f.rect.X - 2, Y: f.rect.Y - 2, W: f.rect.W + 4, H: f.rect.H + 4}) {
			return func() bool { e.toggleFold(f.id); return true }
		}
	}
	for i := range e.decorationSpace.between(y-28, y+28) {
		d := *e.indexedDecoration(i)
		switch {
		case d.kind == "callout" && d.id != "" && in(e.calloutIconBox(d)):
			return func() bool {
				e.colorOpen = !(e.colorOpen && e.colorID == d.id)
				e.colorID, e.colorAt = d.id, e.calloutIconBox(d)
				return true
			}
		case d.kind == "code" && d.foldable && in(e.codeFoldButton(d)):
			return func() bool { e.ToggleCodeFold(d.id); return true }
		case d.kind == "code" && d.id != "" && in(languageButton(d)):
			return func() bool {
				e.langOpen = !(e.langOpen && e.langID == d.id)
				e.langID, e.langAt = d.id, languageButton(d)
				return true
			}
		case d.kind == "code" && d.id != "" && canShowWrapButton(d) && in(wrapButton(d)) && (e.hovered(d.rect, 0) || e.isCodeNoWrap(e.blockByID(d.id))):
			return func() bool { e.ToggleCodeWrap(d.id); return true }
		case d.kind == "code" && d.id != "" && in(copyButton(d)) && e.hovered(d.rect, 0):
			return func() bool { e.copyBlock(d.id); return true }
		case d.kind == "code" && d.id != "" && in(cutButton(d)) && e.hovered(d.rect, 0):
			return func() bool { e.cutCodeContent(d.id); return true }
		case d.kind == "mermaid" && d.id != "" && !d.mermaidHidden && in(mermaidLanguageButton(d)):
			return func() bool {
				e.langOpen = !(e.langOpen && e.langID == d.id)
				e.langID, e.langAt = d.id, mermaidLanguageButton(d)
				return true
			}
		case d.kind == "mermaid" && d.id != "" && d.mermaidHidden && in(mermaidZoomButton(d, e.ReadOnly)) && e.hovered(d.rect, 0):
			return func() bool { return e.openMermaidPreview(d.id) }
		case d.kind == "mermaid" && d.id != "" && d.mermaidHidden && in(mermaidEditButton(d)) && e.hovered(d.rect, 0):
			return func() bool { return e.focusBlockStart(d.id) }
		case d.kind == "mermaid" && d.id != "" && in(mermaidCopyButton(d)) && e.hovered(d.rect, 0):
			return func() bool { e.copyBlock(d.id); return true }
		case d.kind == "table" && e.tableStripAt(d, x, y):
			return func() bool { return e.tableControl(d, x, y) }
		}
	}
	return nil
}

// readOnlyControlAt is the code or diagram button a press at x, y on a
// read-only page runs, or nil.
func (e *Editor) readOnlyControlAt(x, y float32) func() bool {
	in := func(r ui.Rect) bool { return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H }
	for i := range e.decorationSpace.between(y-28, y+28) {
		d := *e.indexedDecoration(i)
		switch {
		case d.id == "":
		case d.kind == "mermaid" && d.mermaidHidden && in(mermaidZoomButton(d, true)) && e.hovered(d.rect, 0):
			return func() bool { return e.openMermaidPreview(d.id) }
		case d.kind == "mermaid" && in(mermaidCopyButton(d)) && e.hovered(d.rect, 0):
			return func() bool { e.copyBlock(d.id); return true }
		case d.kind == "code" && d.foldable && in(e.codeFoldButton(d)):
			return func() bool { e.ToggleCodeFold(d.id); return true }
		case d.kind == "code" && canShowWrapButton(d) && in(wrapButton(d)) && (e.hovered(d.rect, 0) || e.isCodeNoWrap(e.blockByID(d.id))):
			return func() bool { e.ToggleCodeWrap(d.id); return true }
		case d.kind == "code" && in(copyButton(d)) && e.hovered(d.rect, 0):
			return func() bool { e.copyBlock(d.id); return true }
		}
	}
	return nil
}

// copyBlock copies the text of a code block, as its copy button does.
func (e *Editor) copyBlock(id string) {
	for _, leaf := range e.Doc.Leaves() {
		if leaf.Block.ID == id {
			if e.services != (ui.Services{}) {
				e.services.WriteClipboard(leaf.Block.Text())
			}
			e.copiedID, e.copiedAt = id, e.lastInput
			return
		}
	}
}

// cutCodeContent copies the code block's text and clears its content in one
// undoable edit while keeping the code block itself intact.
func (e *Editor) cutCodeContent(id string) {
	if e.ReadOnly || e.services == (ui.Services{}) {
		return
	}
	for _, leaf := range e.Doc.Leaves() {
		if leaf.Block.ID == id {
			e.services.WriteClipboard(leaf.Block.Text())
			if leaf.End > leaf.Start {
				e.Engine.ReplaceLiteral(leaf.Start, leaf.End, "")
				e.SetSelection(leaf.Start, leaf.Start)
				e.sync()
			}
			return
		}
	}
}

// paintHint shows what an empty block is for, as Notion does: the type
// of an empty heading, and on the empty line being written, the slash menu.
func (e *Editor) paintHint(p *ui.Painter, bounds ui.Rect, r row, t *ui.Theme) {
	if e.ReadOnly {
		return
	}
	b := r.leaf.Block
	if r.leaf.Start != r.leaf.End || e.mark != nil || r.emptyColumn {
		return
	}
	hint := ""
	size := float32(16)
	switch {
	case b.Kind == "heading":
		size = []float32{26, 22, 20, 18, 16, 16}[max(1, min(6, b.Level))-1]
		if b.Level == 1 && len(e.Doc.Blocks) > 0 && e.Doc.Blocks[0].ID == b.ID {
			size, hint = 34, i18n.T("请输入标题")
		} else {
			hint = blockLabel(b)
		}
	case b.Kind == "toggle":
		hint = i18n.T("折叠块")
	case e.focused && e.Caret == r.leaf.Start && (b.Kind == "paragraph" || b.Kind == "bullet" || b.Kind == "numbered" || b.Kind == "task"):
		hint = i18n.T("输入「/」插入内容")
	}
	if hint == "" {
		return
	}
	line := r.layout.Caret(0)
	span := ui.Span{Text: hint, Size: size * e.zoomFactor(), Color: e.page.Placeholder}
	if b.Kind == "heading" {
		span.Weight = 500
	}
	_, h := p.MeasureText(0, span)
	dx, dy := e.visualOffset(r)
	p.RichText(bounds.X+r.x+dx, bounds.Y+r.y+dy+line.Y+(max(line.H, h)-h)/2, 0, span)
}

// paintMarker draws the marker of a list item before its first line: a
// dot, its number, or a task's check box.
func (e *Editor) paintMarker(p *ui.Painter, bounds ui.Rect, r row, t *ui.Theme) {
	kind := r.leaf.Block.Kind
	if kind != "bullet" && kind != "numbered" && kind != "task" {
		return
	}
	z := e.zoomFactor()
	dx, dy := e.visualOffset(r)
	line := r.layout.Caret(0)
	cy := bounds.Y + r.y + dy + line.Y + max(line.H, 26*z)/2
	x := bounds.X + r.x + dx
	pg := e.page
	switch kind {
	case "bullet":
		// Nested lists cycle disc, circle and square.
		dotSize := 5.5 * z
		dot := ui.Rect{X: x - 20*z, Y: cy - dotSize/2, W: dotSize, H: dotSize}
		switch r.leaf.Block.Indent % 3 {
		case 0:
			p.Fill(dot, pg.Marker, dotSize/2)
		case 1:
			p.Stroke(dot, pg.Marker, dotSize/2, max(1, z))
		default:
			sq := 5 * z
			p.Fill(ui.Rect{X: x - 19.75*z, Y: cy - sq/2, W: sq, H: sq}, pg.Marker, 0)
		}
	case "numbered":
		indent := r.leaf.Block.Indent
		if e.mapListNumber > 0 {
			indent = e.mapListIndent
		}
		label := listNumber(max(1, r.number), indent) + "."
		span := ui.Span{Text: label, Size: 16 * e.zoomFactor(), Color: pg.Marker, Features: "tnum"}
		w, h := p.MeasureText(0, span)
		p.RichText(x-6*z-w, cy-h/2, 0, span)
	case "task":
		boxSize := 16 * z
		box := ui.Rect{X: x - 24*z, Y: cy - boxSize/2, W: boxSize, H: boxSize}
		if r.leaf.Block.Checked {
			scale := float32(1)
			iconSize := 12 * z
			revealW := iconSize
			if !e.printing && !e.reduceMotion && e.taskAnim != nil {
				if at, ok := e.taskAnim[r.leaf.Block.ID]; ok {
					if at.IsZero() {
						at = p.Now()
						e.taskAnim[r.leaf.Block.ID] = at
					}
					elapsed := p.Now().Sub(at)
					if elapsed >= 0 && elapsed < 200*time.Millisecond {
						u := float64(elapsed) / float64(200*time.Millisecond)
						scale = 1 + 0.14*float32(math.Sin(math.Pi*u)*math.Exp(-1.6*u))
						checkP := min(1, float32(u*1.45))
						revealW = iconSize * checkP
						p.AnimationFrame()
					} else {
						delete(e.taskAnim, r.leaf.Block.ID)
					}
				}
			}
			drawChecked := func() {
				p.Fill(box, pg.Marker.Alpha(0.10), 4*z)
				p.Stroke(box, pg.Marker, 4*z, max(1, 1.2*z))
				iconRect := ui.Rect{X: box.X + 2*z, Y: box.Y + 2*z, W: iconSize, H: iconSize}
				if revealW < iconSize-0.1 {
					p.Clip(ui.Rect{X: iconRect.X, Y: iconRect.Y, W: max(0.5, revealW), H: iconRect.H}, 0, func() {
						p.Icon(iconCheck, iconRect, pg.Marker)
					})
				} else {
					p.Icon(iconCheck, iconRect, pg.Marker)
				}
			}
			if scale != 1 {
				p.Transform(ui.Scaling(scale, scale), box.X+box.W/2, box.Y+box.H/2, drawChecked)
			} else {
				drawChecked()
			}
		} else {
			p.Fill(box, t.Background, 4*z)
			p.Stroke(box, pg.TaskBorder, 4*z, max(1, z))
		}
	}
}

// paintLineNumbers numbers a code block's lines in its left 36; a
// wrapped line keeps one number.
func (e *Editor) paintLineNumbers(p *ui.Painter, bounds ui.Rect, d decoration) {
	idx, ok := e.rowIDs[d.id]
	if !ok {
		return
	}
	r := e.ensureRow(idx)
	if r.layout == nil {
		return
	}
	text := r.leaf.Block.Text()
	clip := !e.printing && e.viewport > 0
	visTop := e.Scroll.Y - 40
	visBot := e.Scroll.Y + e.viewport + 40
	pos := 0
	at := 0
	for i := 0; ; i++ {
		nl := strings.IndexByte(text[pos:], '\n')
		var line string
		if nl < 0 {
			line = text[pos:]
		} else {
			line = text[pos : pos+nl]
		}
		caret := r.layout.Caret(at)
		lineY := r.y + caret.Y
		if clip && lineY > visBot || r.foldH > 0 && caret.Y >= r.foldH {
			break
		}
		if !clip || lineY+max(caret.H, 22) >= visTop {
			span := ui.Span{Text: strconv.Itoa(i + 1), Font: "monospace", Size: 14, Color: e.page.Caption, Features: "tnum"}
			w, h := p.MeasureText(0, span)
			p.RichText(bounds.X+d.rect.X+36-w, bounds.Y+lineY+(22-h)/2, 0, span)
		}
		if nl < 0 {
			break
		}
		pos += nl + 1
		at += document.Len(line) + 1
	}
}

// insertAfter opens a new paragraph below block id with the slash menu
// open in it, as Notion's add button does; an empty paragraph is reused.
func (e *Editor) insertAfter(id string) {
	end := -1
	for _, leaf := range e.Doc.Leaves() {
		if leaf.Block.ID == id || leaf.Owner == id {
			end = leaf.End
		}
	}
	if end < 0 {
		return
	}
	e.UnmarkText()
	e.SetSelection(end, end)
	e.Engine.Insert(document.NewBlock("paragraph", "/"))
	_, caret := e.Engine.Positions()
	e.SetSelection(caret+1, caret+1)
	e.slashDismissed = [2]string{}
	e.RequestFocus, e.reveal = true, true
	e.sync()
}

func (e *Editor) linkAt(at int) string {
	if span, ok := e.linkSpanAt(at); ok {
		return span.url
	}
	return ""
}

// taskBox is the task row at text index at whose checkbox spans x, if any.
func (e *Editor) taskBox(at int, x float32) *row {
	r := e.rowAt(at)
	if r == nil || r.leaf.Block.Kind != "task" || x > r.x || x < r.x-max(float32(28), 28*e.zoomFactor()) {
		return nil
	}
	return r
}

func (e *Editor) toggleTask(at int, x float32) bool {
	r := e.taskBox(at, x)
	if r == nil {
		return false
	}
	wasChecked := r.leaf.Block.Checked
	id := r.leaf.Block.ID
	e.Engine.ToggleTask(id)
	if !wasChecked && !e.reduceMotion {
		if e.taskAnim == nil {
			e.taskAnim = make(map[string]time.Time)
		}
		e.taskAnim[id] = time.Time{}
	} else if e.taskAnim != nil {
		delete(e.taskAnim, id)
	}
	return true
}

// overText reports whether the surface point lies over the text column, from
// the top of the page to just under the last block. A drag selection keeps the
// I-beam wherever it goes; the caller checks that before asking.
func (e *Editor) overText(x, y float32) bool {
	const slack = 24
	left, right := e.textSpan(y)
	return x >= left && x <= right && y <= e.contentEnd+slack
}

// textSpan is the horizontal extent of the page's content at height y: the
// text column, widened to a table that spans past it (tableSpan) together
// with the strip of row and column controls above and beside its grid.
func (e *Editor) textSpan(y float32) (left, right float32) {
	left, right = e.padding, e.width-e.padding
	for i := range e.decorationSpace.between(y-40, y+40) {
		d := e.indexedDecoration(i)
		if d.kind != "table" || y < d.rect.Y-22 || y > d.rect.Y+d.rect.H+8 {
			continue
		}
		left = min(left, d.rect.X-tableBarGap-tableBar)
		right = max(right, d.rect.X+d.rect.W)
	}
	return left, right
}

// hoverCursor is the pointer shape over surface point x, y while nothing is
// pressed: a hand over links and active controls, the arrow off the text
// column or on a code scrollbar, and false where the surface's I-beam stays.
func (e *Editor) hoverCursor(mods ui.Modifiers, x, y float32) (ui.Cursor, bool) {
	if !e.ReadOnly {
		if h, add := e.blockControlAt(x, y); h != nil {
			if add {
				return ui.CursorPointer, true
			}
			return ui.CursorGrab, true
		}
	}
	if _, _, ok := e.codeScrollbarAt(x, y); ok {
		return ui.CursorDefault, true
	}
	switch {
	case e.controlAt(x, y) != nil, e.overFootnote(x, y), e.overTask(x, y), e.overLink(mods, x, y):
		return ui.CursorPointer, true
	case !e.overText(x, y):
		// The surface spans the whole pane for presses in the margins, but
		// only the text column reads as editable.
		return ui.CursorDefault, true
	}
	return 0, false
}

// overTask reports whether x, y is on a task's checkbox, as toggleTask tests.
func (e *Editor) overTask(x, y float32) bool {
	at, ok := e.IndexForPoint(ui.Point{X: x, Y: y})
	if !ok {
		return false
	}
	return e.taskBox(at, x) != nil
}

// overLink keeps a link's hover shape when the page is locked. Editing stays
// guarded by the input handlers; Cmd-click still follows links in either mode.
func (e *Editor) overLink(mods ui.Modifiers, x, y float32) bool {
	if mods&ui.Cmd != 0 {
		if _, ok := e.linkAtPoint(x, y, false); ok && e.openLink != nil {
			return true
		}
		return e.openWiki != nil && e.wikiAtPoint(x, y) != "" || e.openTag != nil && e.tagAtPoint(x, y) != ""
	}
	if mods != 0 {
		return false
	}
	_, ok := e.linkAtPoint(x, y, true)
	return ok
}

// The painted grip and add button share hit geometry with press and hover.
func (e *Editor) blockControlAt(x, y float32) (*blockHandle, bool) {
	first, end := e.visibleHandleRange(y-64, y+64)
	for i := first; i < end; i++ {
		h := e.indexedHandle(i)
		localY := y - e.ownerVisualDY(h.id)
		if h.rect.Contains(x, localY) {
			return h, false
		}
		if h.plus().Contains(x, localY) {
			return h, true
		}
	}
	return nil, false
}

func (e *Editor) structuralPointer(ev ui.InputEvent) bool {
	if e.ReadOnly {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			if act := e.readOnlyControlAt(ev.X, ev.Y); act != nil {
				return act()
			}
			if ev.Clicks < 2 {
				return false
			}
			// A double click on a hidden diagram opens it, as its zoom
			// button does.
			for i := range e.decorationSpace.between(ev.Y-28, ev.Y+28) {
				d := *e.indexedDecoration(i)
				r := d.rect
				if d.id != "" && d.kind == "mermaid" && d.mermaidHidden && ev.X >= r.X && ev.X <= r.X+r.W && ev.Y >= r.Y && ev.Y <= r.Y+r.H {
					return e.openMermaidPreview(d.id)
				}
			}
		}
		return false
	}
	if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
		e.commitFrontmatterEdit()
		e.closeHeader()
		if e.hoverControl(ev.X, ev.Y) {
			return true
		}
		if g, ok := e.gapAt(ev.X, ev.Y); ok && ev.Mods == 0 {
			e.fillGap(g)
			return true
		}
		e.colorOpen, e.langOpen = false, false
		e.tableSel = tableSelection{}
		for ri := range e.resizers {
			resize := *e.indexedResizer(ri)
			if math.Abs(float64(ev.X-resize.x)) < 5 && ev.Y >= resize.y && ev.Y <= resize.y+resize.h {
				if ev.Clicks >= 2 && resize.col >= 0 && resize.col+1 < len(resize.widths) {
					widths := append([]float32(nil), resize.widths...)
					half := (widths[resize.col] + widths[resize.col+1]) * 0.5
					widths[resize.col], widths[resize.col+1] = half, half
					e.Engine.SetWidths(resize.id, widths)
					e.resizing = nil
					e.resizeMoved = false
					return true
				}
				value := resize
				e.resizing = &value
				e.resizeX = ev.X
				e.resizeMoved = false
				return true
			}
		}
		if h, add := e.blockControlAt(ev.X, ev.Y); h != nil {
			if add {
				e.insertAfter(h.id)
				return true
			}
			if !e.blockSelected(h.id) {
				e.clearBlocks()
			}
			e.dragID, e.dropIndex = h.id, h.index
			e.dragStartY, e.dragY, e.dragActive = ev.Y, ev.Y, false
			return true
		}
	}
	if e.tableDragPointer(ev) {
		return true
	}
	if e.resizing != nil {
		if ev.Kind == ui.InputPointerMove {
			e.resizeX = ev.X
			if abs32(ev.X-e.resizing.x) > 8 {
				e.resizeMoved = true
			}
			return true
		}
		if ev.Kind == ui.InputPointerUp {
			r := e.resizing
			widths := append([]float32(nil), r.widths...)
			delta, _ := clampedResizeDelta(r, e.resizeX, e.resizeMoved)
			widths[r.col] += delta
			widths[r.col+1] -= delta
			e.Engine.SetWidths(r.id, widths)
			e.resizing = nil
			e.resizeMoved = false
			return true
		}
	}
	if e.dragID != "" {
		if ev.Kind == ui.InputPointerMove {
			e.dragY = ev.Y
			if !e.dragActive && abs32(ev.Y-e.dragStartY) > 4 {
				e.dragActive = true
			}
			if idx := sort.Search(len(e.handles), func(i int) bool { return e.indexedHandle(i).top-6 > ev.Y }) - 1; idx >= 0 {
				e.dropIndex = e.handles[idx].index
			} else if len(e.handles) > 0 {
				e.dropIndex = e.handles[0].index
			}
			return true
		}
		if ev.Kind == ui.InputPointerUp {
			old := 0
			for _, h := range e.handles {
				if h.id == e.dragID {
					old = h.index
				}
			}
			switch {
			case !e.dragActive && old == e.dropIndex:
				e.menuOpen, e.menuID, e.menuSub = true, e.dragID, ""
				e.menuScroll = ui.ScrollState{}
			case old == e.dropIndex:
				e.commitBlockDragMotion()
			case len(e.blocks.ids) > 1 && e.blockSelected(e.dragID):
				// The selected blocks go together, before the block the line
				// shows.
				e.commitBlockDragMotion()
				e.Engine.MoveBlocks(e.BlockSelection(), e.dropIndex)
			default:
				e.commitBlockDragMotion()
				e.Engine.MoveBlock(e.dragID, e.dropIndex)
			}
			e.dragID, e.dragActive = "", false
			e.RequestFocus = true
			return true
		}
	}
	return false
}

// fileDropAt is where files dropped at y on the page go: before the
// top-level block whose upper half y is in, or after the last, and the y
// of the line showing it.
func (e *Editor) fileDropAt(y float32) (int, float32) {
	end := e.contentEnd
	for j := range e.handles {
		h := *e.indexedHandle(j)
		bottom := end
		if j+1 < len(e.handles) {
			bottom = e.indexedHandle(j + 1).top
		}
		if y < (h.top+bottom)/2 {
			return h.index, h.top
		}
	}
	return len(e.Doc.Blocks), end + 4
}

func blockLabel(b *document.Block) string {
	switch b.Kind {
	case "heading":
		return fmt.Sprintf(i18n.T("标题 %d"), b.Level)
	case "code":
		return i18n.T("代码块")
	case "cell":
		return i18n.T("表格")
	case "quote":
		return i18n.T("引用")
	case "task":
		return i18n.T("任务")
	case "bullet":
		return i18n.T("无序列表")
	case "numbered":
		return i18n.T("有序列表")
	case "callout":
		return i18n.T("高亮块")
	case "toggle":
		return i18n.T("折叠块")
	}
	return i18n.T("正文")
}

func (e *Editor) Focused() bool { return e.focused }

// contentSpanAt returns the horizontal bounds of editable content at y in
// surface coordinates: the standard prose column, widened for any wide table
// spanning past the column margins at that vertical position.
func (e *Editor) contentSpanAt(y float32) (left, right float32) {
	left = e.padding
	right = e.padding + e.bodyWidth()
	for i := range e.decorationSpace.between(y-2, y+2) {
		d := *e.indexedDecoration(i)
		if d.kind == "table" && y >= d.rect.Y && y <= d.rect.Y+d.rect.H {
			left = min(left, d.rect.X)
			right = max(right, d.rect.X+d.rect.W)
		}
	}
	return left, right
}

// inSideMargin reports whether (x, y) lies in the left or right page margin
// outside the editable content column at y.
func (e *Editor) inSideMargin(x, y float32) bool {
	left, right := e.contentSpanAt(y)
	return x < left || x > right
}

// inInlineMathPopover reports whether (x, y) lies inside the active inline
// math editor popover.
func (e *Editor) inInlineMathPopover(x, y float32) bool {
	pop := e.inlinePopRect
	return e.inlinePopLayout != nil && pop.W > 0 &&
		x >= pop.X && x <= pop.X+pop.W && y >= pop.Y && y <= pop.Y+pop.H
}

// blur exits active editing on the writing surface, hiding the caret and
// dismissing transient block, formula, and menu states.
func (e *Editor) blur() {
	e.UnmarkText()
	if e.Anchor != e.Caret {
		e.SetSelection(e.Caret, e.Caret)
	}
	e.clearBlocks()
	e.blocks.marquee, e.blocks.marqueeArm = false, false
	e.dragging = false
	e.pendingLink = linkSpan{}
	e.inlineEditing = ""
	e.inlineMath = inlineMathEdit{}
	e.inlinePopRect = ui.Rect{}
	e.inlinePopLayout = nil
	e.mathEditing = ""
	e.mermaidEditing = ""
	e.slashOpen = false
	e.wiki.open = false
	e.complete.open = false
	e.menuOpen, e.menuID, e.menuSub = false, "", ""
	e.colorOpen, e.langOpen = false, false
	e.linkOpen = false
	e.markPop = markPopover{}
	e.annotatePanel = false
	e.tableSel = tableSelection{}
	e.cellFillOpen = false
	e.closeHeader()
	e.commitFrontmatterEdit()
	if e.imageCaptionID != "" {
		e.imageCaptionID = ""
		e.ready = false
	}
	e.focused = false
	e.RequestFocus = false
	e.blurStage = blurHold
}

// listNumber writes n as nested ordered lists count: 1, a, i by depth.
func listNumber(n, indent int) string {
	switch indent % 3 {
	case 1:
		out := ""
		for n > 0 {
			n--
			out = string(rune('a'+n%26)) + out
			n /= 26
		}
		return out
	case 2:
		var out strings.Builder
		for _, v := range []struct {
			value int
			digit string
		}{{1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"}, {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}} {
			for n >= v.value {
				out.WriteString(v.digit)
				n -= v.value
			}
		}
		return out.String()
	}
	return fmt.Sprint(n)
}

// toggleFold folds or unfolds block id; a caret folded away moves to the
// end of the block that hides it.
func (e *Editor) toggleFold(id string) {
	if b := e.blockByID(id); b != nil && b.Folded {
		e.unfoldPending = true
	}
	e.Engine.ToggleFold(id)
	e.sync()
	leaf := e.Engine.LeafAt(e.Caret)
	hidden := e.Doc.HiddenBlocks()
	if hidden[leaf.Owner] == id || hidden[leaf.Block.ID] == id {
		for _, l := range e.Doc.Leaves() {
			if l.Block.ID == id {
				e.SetSelection(l.End, l.End)
			}
		}
	}
}

// revealCaret unfolds a section the caret has moved into, as by arrow keys,
// undo or a search, so the caret is never inside folded text.
func (e *Editor) revealCaret() {
	key := [2]uint64{e.Revision(), uint64(e.Caret)}
	if key == e.revealKey {
		return
	}
	e.revealKey = key
	leaf := e.Engine.LeafAt(e.Caret)
	if e.Engine.Reveal(leaf.Owner) || e.Engine.Reveal(leaf.Block.ID) {
		e.unfoldPending = true
		e.sync()
		e.revealKey = [2]uint64{e.Revision(), uint64(e.Caret)}
	}
}

// ToggleFoldAtCaret folds or unfolds the heading or list item holding the
// caret.
func (e *Editor) ToggleFoldAtCaret() {
	leaf := e.Engine.LeafAt(e.Caret)
	e.toggleFold(leaf.Block.ID)
}

// UnfoldAll opens every folded heading and list item.
func (e *Editor) UnfoldAll() {
	var walk func([]*document.Block)
	walk = func(blocks []*document.Block) {
		for _, b := range blocks {
			if b.Folded {
				e.unfoldPending = true
				e.Engine.ToggleFold(b.ID)
			}
			walk(b.Children)
		}
	}
	walk(e.Doc.Blocks)
	e.sync()
}

// columnWidth is the text column's width: the reader's, kept between 560
// and 1200, or 820.
// TextPadding is the margin either side of the text column in a page
// width wide, column as Options.Column: Markdown source mode sets its text
// where the rich text was.
func TextPadding(width, column float32) float32 {
	left, _ := pagePadding(width, pageColumn(width, column), false)
	return left
}

// pagePadding returns the left and right margins of a page width wide with
// a text column of column. On screen the left margin never drops below 80,
// so the block handles and the + button left of every block stay whole in
// narrow panes; the right margin narrows to 24-46. Paper keeps symmetric
// 46 margins. Ported from ArcMD fc82f6c.
func pagePadding(width, column float32, printing bool) (left, right float32) {
	center := (width - column) / 2
	if printing {
		left = max(46, center)
		return left, left
	}
	left = max(80, center)
	right = max(min(float32(46), max(24, width*0.12)), center)
	return left, right
}

// FullColumn as Options.Column spans the text column across the page,
// keeping only the page's margins (ArcMD 8e9fecf).
const FullColumn = -1

// pageColumn is the text column of a page width wide for Options.Column.
func pageColumn(width, column float32) float32 {
	if column < 0 {
		return width
	}
	return columnWidth(column)
}

func columnWidth(w float32) float32 {
	if w <= 0 {
		return 820
	}
	return max(560, min(1200, w))
}

// bodyFamily is the family list body text is set in.
func bodyFamily(family string) string {
	if family == "" {
		return "system-ui"
	}
	return family
}

// Padding is the left margin of the page's text column, as last laid out.
func (e *Editor) Padding() float32 { return e.padding }

// bodyWidth returns the prose column width between the left and right page margins.
func (e *Editor) bodyWidth() float32 {
	return max(80, e.width-e.padding-e.rightPadding)
}

// paintKeycaps draws 3-layer rounded 3D keycap surfaces behind Style.Kbd stretches.
func (e *Editor) paintKeycaps(p *ui.Painter, bounds ui.Rect, r row) {
	if r.layout == nil || r.mathHidden || r.mermaidHidden || r.leaf.Block == nil || r.leaf.Block.Kind == "code" || r.leaf.Block.Kind == "math" || r.leaf.Block.Kind == "raw" {
		return
	}
	runs := kbdRuns(r.leaf.Block.Runs)
	if len(runs) == 0 {
		return
	}
	size := r.size
	if size <= 0 {
		size = 16
	}
	for _, kr := range runs {
		rects := r.layout.SelectionRects(ui.TextInputRange{Start: kr.start, End: kr.end})
		if k := len(rects) - 1; k >= 0 && kr.trimLast {
			rects[k].W -= trailingPadAt(r.leaf.Block.Runs, kr.end, size)
		}
		for _, rect := range rects {
			if rect.W < 1 || rect.H <= 0 {
				continue
			}
			faceX := bounds.X + r.x + rect.X - 3.5
			faceW := rect.W + 7
			faceH := min(rect.H-1, max(15, size*0.84*1.55))
			faceY := bounds.Y + r.y + rect.Y + (rect.H-faceH)/2 - 0.5
			const rad = float32(4.5)
			p.Fill(ui.Rect{X: faceX, Y: faceY + 1.5, W: faceW, H: faceH}, e.page.CodeBorder, rad)
			p.Fill(ui.Rect{X: faceX, Y: faceY, W: faceW, H: faceH}, e.page.Popover, rad)
			p.Stroke(ui.Rect{X: faceX, Y: faceY, W: faceW, H: faceH}, e.page.CodeBorder, rad, 1)
		}
	}
}
