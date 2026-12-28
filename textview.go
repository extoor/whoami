package main

// The console form (format "text", what curl gets): the same facts as the raw form, drawn as tables with Charm
// lipgloss. Colours are the 16 basic ANSI colours, so the client's terminal theme (light or dark) decides how they look;
// the server cannot ask the client's terminal. Every client-controlled string goes through safeText first, so it can
// neither carry escape sequences nor break the table (control characters, line breaks become visible escapes).

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
)

const (
	// maxTableWidth: wider tables (long header values) wrap their cells to this width, so the borders stay intact on
	// an ordinary terminal.
	maxTableWidth = 120
	// maxTableValue: a header value is cut to this many bytes in the tables (raw and JSON show maxShownValue). Drawing
	// and wrapping cost grows with the text: the largest page (maxShownHeaders values of maxShownValue bytes) would
	// take ~38 ms and ~11 MB per request in full, a cheap way to exhaust the memory limit.
	maxTableValue = 256
)

var (
	styleTitle  = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	styleKey    = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true).Padding(0, 1)
	styleCell   = lipgloss.NewStyle().Padding(0, 1)
	styleHidden = styleCell.Faint(true).Italic(true)
	styleHead   = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true).Padding(0, 1)
	styleBorder = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleNote   = lipgloss.NewStyle().Faint(true)
)

// section is one titled table: rows of cells, optional column headers, and which rows show a hidden value.
type section struct {
	title   string
	headers []string
	rows    [][]string
	hidden  map[int]bool
}

func (s section) table(width int) *table.Table {
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(styleBorder).
		BorderRow(false).
		Rows(s.rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			switch {
			case row == table.HeaderRow:
				return styleHead
			case col == 0:
				return styleKey
			case s.hidden[row]:
				return styleHidden
			}
			return styleCell
		})
	if len(s.headers) > 0 {
		t.Headers(s.headers...)
	}
	if width > 0 {
		t.Width(width).Wrap(true)
	}
	return t
}

// renderTable writes the console form; times in the server's local time zone.
func renderTable(w http.ResponseWriter, in Info) error {
	kv := func(k, v string) []string { return []string{k, safeText(v)} }

	server := section{title: "Server"}
	if in.Name != "" {
		server.rows = append(server.rows, kv("Name", in.Name))
	}
	server.rows = append(server.rows, kv("Hostname", in.Hostname))
	for _, ip := range in.IPs {
		server.rows = append(server.rows, kv("IP", ip))
	}
	server.rows = append(server.rows,
		kv("Version", in.Version),
		kv("Time", in.Time.In(time.Local).Format("2006-01-02 15:04:05 MST")))

	req := section{title: "Request", rows: [][]string{
		kv("Request", in.Request.Method+" "+in.Request.URI+" "+in.Request.Proto),
		kv("Host", in.Request.Host),
		kv("Client", in.Request.ClientIP),
		kv("RemoteAddr", in.Request.RemoteAddr),
	}}

	hdrs := section{
		title:   "Headers (" + strconv.Itoa(len(in.Request.Headers)) + ")",
		headers: []string{"Name", "Value"},
		hidden:  map[int]bool{},
	}
	for i, h := range in.Request.Headers {
		v := safeText(boundTo(h.Value, maxTableValue))
		if h.Redacted {
			v = "[" + v + "]"
			hdrs.hidden[i] = true
		}
		hdrs.rows = append(hdrs.rows, []string{safeText(h.Name), v})
	}

	sections := []section{server, req, hdrs}
	var b strings.Builder
	for i, s := range sections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(styleTitle.Render(s.title) + "\n")
		// natural width; a table wider than maxTableWidth (long header values) wraps its cells instead
		t := s.table(0).String()
		if lipgloss.Width(t) > maxTableWidth {
			t = s.table(maxTableWidth).String()
		}
		b.WriteString(t + "\n")
	}
	if in.Request.HeadersOmitted > 0 {
		b.WriteString(styleNote.Render("("+strconv.Itoa(in.Request.HeadersOmitted)+" more headers not shown)") + "\n")
	}
	b.WriteString(styleNote.Render("Full values, plain text: ?format=raw · JSON: ?format=json · "+
		"credentials and cookies are never shown") + "\n")
	_, err := w.Write([]byte(b.String()))
	return err
}
