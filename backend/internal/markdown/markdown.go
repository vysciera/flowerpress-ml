// Package markdown renders the Markdown dialect the Flowerpress editor
// writes, to HTML, for pages made without the frontend (the static-site
// export). It follows frontend/src/lib/text.js: headings with anchors,
// emphasis, strike, underline, code, links, images, lists and task lists,
// tables, block quotes, footnotes, alignment blocks, page breaks, internal
// links ([[kind:key|label]]) and image directives (::: image key, spreads).
package markdown

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

// Image is an image a directive may place.
type Image struct {
	Src, SrcSet, Alt, Caption, Layout string
	FocalX, FocalY                    float64
}

// Reference is what an internal link points at.
type Reference struct {
	URL, Title string
	Hidden     bool
}

// Options supply the page's images and references and map internal URLs.
type Options struct {
	Images     map[string]Image
	References map[string]Reference // by key; nil leaves internal links to their default routes
	// URL rewrites site-relative URLs ("/projects/x", "/m/…"); nil keeps them.
	URL func(string) string
}

var (
	reInternal  = regexp.MustCompile(`(?i)\[\[(project|article|exhibition|artifact|application|node):([^\]|]+)(?:\|([^\]]+))?\]\]`)
	reImageRef  = regexp.MustCompile(`(?i)\[\[image:([^\]|]+)(?:\|([^\]]+))?\]\]`)
	reKeyShape  = regexp.MustCompile(`(?i)^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	reHasLetter = regexp.MustCompile(`(?i)[a-z]`)
	reFootDef   = regexp.MustCompile(`^\[\^([A-Za-z0-9_-]+)\]:\s+(.+)$`)

	reBlank      = regexp.MustCompile(`^\s*$`)
	reSpreadOpen = regexp.MustCompile(`(?i)^\s*:::\s*start-spread\s*$`)
	reSpreadEnd  = regexp.MustCompile(`(?i)^\s*:::\s*end-spread\s*$`)
	reImageDir   = regexp.MustCompile(`(?i)^\s*:::\s*image\s+([A-Za-z0-9._:-]+)\s*$`)
	reAlign      = regexp.MustCompile(`(?i)^\s*:::\s*align-(left|center|right)\s*$`)
	reCloseDir   = regexp.MustCompile(`^\s*:::\s*$`)
	rePageBreak  = regexp.MustCompile(`(?i)^\s*:::\s*pagebreak\s*$|^\s*<!--\s*pagebreak\s*-->\s*$`)
	reFence      = regexp.MustCompile("^\\s{0,3}(```|~~~)\\s*([^\\s]*)\\s*$")
	reHeading    = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*$`)
	reRule       = regexp.MustCompile(`^\s{0,3}((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$`)
	reQuote      = regexp.MustCompile(`^\s{0,3}>`)
	reQuoteStrip = regexp.MustCompile(`^\s{0,3}>\s?`)
	reTableSep   = regexp.MustCompile(`^\s*\|?\s*:?-{3,}:?(?:\s*\|\s*:?-{3,}:?)+\s*\|?\s*$`)
	reTableHint  = regexp.MustCompile(`^\s*\|?\s*:?-{3,}:?`)
	reListItem   = regexp.MustCompile(`^\s{0,3}([-+*]|\d+\.)\s+(.+)$`)
	reOrdered    = regexp.MustCompile(`\d+\.`)
	reTask       = regexp.MustCompile(`^\[([ xX])\]\s+(.+)$`)
	reBlockList  = regexp.MustCompile(`^\s{0,3}([-+*]|\d+\.)\s+`)
	reDirective  = regexp.MustCompile(`^\s*:::`)
	reHeadPlain  = regexp.MustCompile("[*_`~+\\[\\]]")
	reSlug       = regexp.MustCompile(`[^a-z0-9]+`)

	reCode     = regexp.MustCompile("`([^`]+)`")
	reImg      = regexp.MustCompile(`!\[([^\]]*)\]\(([^\s)]+)(?:\s+["']([^"']*)["'])?\)`)
	reLink     = regexp.MustCompile(`\[([^\]]+)\]\(([^\s)]+)(?:\s+["']([^"']*)["'])?\)`)
	reAutoLink = regexp.MustCompile(`(?i)&lt;(https?://[^&\s]+)&gt;`)
	reFootRef  = regexp.MustCompile(`\[\^([A-Za-z0-9_-]+)\]`)
	reDel      = regexp.MustCompile(`~~([^~]+)~~`)
	reUnder    = regexp.MustCompile(`\+\+([^+\n]+)\+\+`)
	reStrong1  = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reStrong2  = regexp.MustCompile(`__([^_]+)__`)
	reEm1      = regexp.MustCompile(`(^|[^*])\*([^*\n]+)\*`)
	reEm2      = regexp.MustCompile(`(^|[^_])_([^_\n]+)_`)
	reSafeURL  = regexp.MustCompile(`(?i)^(https?://|mailto:|/|#)`)
	reExternal = regexp.MustCompile(`(?i)^https?://`)
)

type renderer struct {
	opts      Options
	footnotes map[string]string
	headings  map[string]int
}

// Slugify matches the frontend's heading anchors.
func Slugify(s string) string {
	return strings.Trim(reSlug.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-"), "-")
}

func esc(s string) string { return html.EscapeString(s) }

func (r *renderer) url(raw string) string {
	u := strings.TrimSpace(raw)
	if !reSafeURL.MatchString(u) {
		return "#"
	}
	if strings.HasPrefix(u, "/") && r.opts.URL != nil {
		return r.opts.URL(u)
	}
	return u
}

// preprocess turns internal links into Markdown links, or plain words when
// the target is hidden.
func (r *renderer) preprocess(src string) string {
	src = reInternal.ReplaceAllStringFunc(src, func(m string) string {
		p := reInternal.FindStringSubmatch(m)
		kind, target, label := strings.ToLower(p[1]), strings.TrimSpace(p[2]), p[3]
		if !reHasLetter.MatchString(target) || !reKeyShape.MatchString(target) {
			return m
		}
		ref, ok := r.opts.References[target]
		text := strings.TrimSpace(label)
		if text == "" {
			text = ref.Title
		}
		if text == "" {
			text = target
		}
		if r.opts.References != nil && (!ok || ref.Hidden) {
			return text
		}
		href := ref.URL
		if href == "" {
			switch kind {
			case "exhibition":
				href = "/exhibitions/" + target
			case "article":
				href = "/articles/" + target
			default:
				href = "/projects/" + target
			}
		}
		return "[" + text + "](" + href + ")"
	})
	return reImageRef.ReplaceAllStringFunc(src, func(m string) string {
		p := reImageRef.FindStringSubmatch(m)
		text := strings.TrimSpace(p[2])
		if text == "" {
			text = strings.TrimSpace(p[1])
		}
		return "[" + text + "](#image-" + strings.TrimSpace(p[1]) + ")"
	})
}

// Render renders src to HTML.
func Render(src string, opts Options) string {
	r := &renderer{opts: opts, footnotes: map[string]string{}, headings: map[string]int{}}
	source := strings.ReplaceAll(strings.ReplaceAll(r.preprocess(src), "\r\n", "\n"), "\r", "\n")
	var lines []string
	var order []string
	for _, line := range strings.Split(source, "\n") {
		if m := reFootDef.FindStringSubmatch(line); m != nil {
			if _, seen := r.footnotes[m[1]]; !seen {
				order = append(order, m[1])
			}
			r.footnotes[m[1]] = m[2]
			continue
		}
		lines = append(lines, line)
	}
	out := r.blocks(lines)
	var used []string
	for _, id := range order {
		if strings.Contains(source, "[^"+id+"]") {
			used = append(used, id)
		}
	}
	if len(used) > 0 {
		var b strings.Builder
		b.WriteString(`<section class="footnotes"><hr><ol>`)
		for _, id := range used {
			fmt.Fprintf(&b, `<li id="fn-%s">%s <a href="#fnref-%s" aria-label="Back to reference">↩</a></li>`, id, r.inline(r.footnotes[id]), id)
		}
		b.WriteString(`</ol></section>`)
		out += b.String()
	}
	return out
}

func (r *renderer) inline(value string) string {
	var codes []string
	text := reCode.ReplaceAllStringFunc(value, func(m string) string {
		codes = append(codes, "<code>"+esc(reCode.FindStringSubmatch(m)[1])+"</code>")
		return "\x00CODE" + strconv.Itoa(len(codes)-1) + "\x00"
	})
	text = esc(text)
	text = reImg.ReplaceAllStringFunc(text, func(m string) string {
		p := reImg.FindStringSubmatch(m)
		src := r.url(html.UnescapeString(p[2]))
		if src == "#" {
			return m
		}
		title := ""
		if p[3] != "" {
			title = ` title="` + p[3] + `"`
		}
		return `<img src="` + esc(src) + `" alt="` + p[1] + `"` + title + ` loading="lazy">`
	})
	text = reLink.ReplaceAllStringFunc(text, func(m string) string {
		p := reLink.FindStringSubmatch(m)
		href := r.url(html.UnescapeString(p[2]))
		attrs := ""
		if p[3] != "" {
			attrs += ` title="` + p[3] + `"`
		}
		if reExternal.MatchString(href) {
			attrs += ` target="_blank" rel="noopener noreferrer"`
		}
		return `<a href="` + esc(href) + `"` + attrs + `>` + p[1] + `</a>`
	})
	text = reAutoLink.ReplaceAllString(text, `<a href="$1" target="_blank" rel="noopener noreferrer">$1</a>`)
	text = reFootRef.ReplaceAllStringFunc(text, func(m string) string {
		id := reFootRef.FindStringSubmatch(m)[1]
		if _, ok := r.footnotes[id]; !ok {
			return m
		}
		return `<sup class="footnote-reference"><a href="#fn-` + id + `" id="fnref-` + id + `">` + id + `</a></sup>`
	})
	text = reDel.ReplaceAllString(text, `<del>$1</del>`)
	text = reUnder.ReplaceAllString(text, `<u>$1</u>`)
	text = reStrong1.ReplaceAllString(text, `<strong>$1</strong>`)
	text = reStrong2.ReplaceAllString(text, `<strong>$1</strong>`)
	text = reEm1.ReplaceAllString(text, `$1<em>$2</em>`)
	text = reEm2.ReplaceAllString(text, `$1<em>$2</em>`)
	text = strings.ReplaceAll(text, "  \n", "<br>")
	for i, c := range codes {
		text = strings.Replace(text, "\x00CODE"+strconv.Itoa(i)+"\x00", c, 1)
	}
	return text
}

func at(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}

func isBlockStart(lines []string, i int) bool {
	line, next := at(lines, i), at(lines, i+1)
	return reBlank.MatchString(line) || reHeading.MatchString(line) || reFence.MatchString(line) ||
		reQuote.MatchString(line) || reBlockList.MatchString(line) || reRule.MatchString(line) ||
		reDirective.MatchString(line) || rePageBreak.MatchString(line) ||
		(strings.Contains(line, "|") && reTableHint.MatchString(next))
}

func splitCells(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimSuffix(strings.TrimPrefix(t, "|"), "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(t); i++ {
		switch {
		case t[i] == '\\' && i+1 < len(t) && t[i+1] == '|':
			cur.WriteByte('|')
			i++
		case t[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(t[i])
		}
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

func focal(v float64) float64 {
	if v > 0 && v <= 100 {
		return v
	}
	return 50
}

func (r *renderer) figure(id string, img Image) string {
	if img.Src == "" {
		return ""
	}
	layout := strings.ToLower(img.Layout)
	switch layout {
	case "left", "right", "wide", "full", "center":
	default:
		layout = "center"
	}
	alt := img.Alt
	srcset := ""
	if img.SrcSet != "" {
		srcset = ` srcset="` + esc(img.SrcSet) + `" sizes="(max-width: 900px) 100vw, 900px"`
	}
	caption := ""
	if img.Caption != "" {
		caption = "<figcaption>" + r.inline(img.Caption) + "</figcaption>"
	}
	return fmt.Sprintf(`<figure id="image-%s" class="article-inline-image article-inline-image--%s"><img src="%s"%s alt="%s" loading="lazy" style="object-position:%g%% %g%%">%s</figure>`,
		esc(id), layout, esc(img.Src), srcset, esc(alt), focal(img.FocalX), focal(img.FocalY), caption)
}

func (r *renderer) blocks(lines []string) string {
	var out []string
	i := 0
	for i < len(lines) {
		line := lines[i]
		if reBlank.MatchString(line) {
			n := 0
			for i < len(lines) && reBlank.MatchString(lines[i]) {
				n++
				i++
			}
			for extra := 1; extra < n; extra++ {
				out = append(out, `<div class="markdown-blank-line" aria-hidden="true"></div>`)
			}
			continue
		}
		if reSpreadOpen.MatchString(line) {
			var stage, prose []string
			i++
			for i < len(lines) && !reSpreadEnd.MatchString(lines[i]) {
				if m := reImageDir.FindStringSubmatch(lines[i]); m != nil && len(stage) < 3 {
					if img, ok := r.opts.Images[m[1]]; ok && img.Src != "" {
						stage = append(stage, fmt.Sprintf(`<figure class="article-spread-image"><img src="%s" alt="%s" loading="lazy"></figure>`, esc(img.Src), esc(img.Alt)))
					}
				} else if !reBlank.MatchString(lines[i]) {
					prose = append(prose, lines[i])
				}
				i++
			}
			if i < len(lines) {
				i++
			}
			if len(stage) > 0 {
				note := ""
				if len(prose) > 0 {
					note = `<div class="article-spread-prose markdown-body">` + r.blocks(prose) + `</div>`
				}
				out = append(out, fmt.Sprintf(`<section class="article-inline-spread count-%d"><div class="article-inline-spread-stage">%s</div>%s</section>`, len(stage), strings.Join(stage, ""), note))
			}
			continue
		}
		if m := reImageDir.FindStringSubmatch(line); m != nil {
			if img, ok := r.opts.Images[m[1]]; ok {
				if h := r.figure(m[1], img); h != "" {
					out = append(out, h)
				}
			}
			i++
			continue
		}
		if m := reAlign.FindStringSubmatch(line); m != nil {
			var inner []string
			i++
			for i < len(lines) && !reCloseDir.MatchString(lines[i]) {
				inner = append(inner, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			out = append(out, `<div class="markdown-align markdown-align--`+strings.ToLower(m[1])+`">`+r.blocks(inner)+`</div>`)
			continue
		}
		if rePageBreak.MatchString(line) {
			out = append(out, `<hr class="page-break">`)
			i++
			continue
		}
		if m := reFence.FindStringSubmatch(line); m != nil {
			lang := ""
			if m[2] != "" {
				lang = ` class="language-` + esc(m[2]) + `"`
			}
			closer := regexp.MustCompile(`^\s{0,3}` + regexp.QuoteMeta(m[1]))
			var code []string
			i++
			for i < len(lines) && !closer.MatchString(lines[i]) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			out = append(out, `<pre><code`+lang+`>`+esc(strings.Join(code, "\n"))+`</code></pre>`)
			continue
		}
		if m := reHeading.FindStringSubmatch(line); m != nil {
			level := len(m[1])
			plain := reHeadPlain.ReplaceAllString(m[2], "")
			base := Slugify(plain)
			if base == "" {
				base = "section"
			}
			count := r.headings[base]
			r.headings[base] = count + 1
			id := base
			if count > 0 {
				id = fmt.Sprintf("%s-%d", base, count+1)
			}
			out = append(out, fmt.Sprintf(`<h%d id="%s">%s<a class="heading-anchor" href="#%s" aria-label="Link to %s">#</a></h%d>`, level, id, r.inline(m[2]), id, esc(plain), level))
			i++
			continue
		}
		if reRule.MatchString(line) {
			out = append(out, `<hr>`)
			i++
			continue
		}
		if reQuote.MatchString(line) {
			var quoted []string
			for i < len(lines) && reQuote.MatchString(lines[i]) {
				quoted = append(quoted, reQuoteStrip.ReplaceAllString(lines[i], ""))
				i++
			}
			out = append(out, `<blockquote>`+r.blocks(quoted)+`</blockquote>`)
			continue
		}
		if strings.Contains(line, "|") && reTableSep.MatchString(at(lines, i+1)) {
			headers := splitCells(line)
			var aligns []string
			for _, c := range splitCells(lines[i+1]) {
				switch {
				case strings.HasPrefix(c, ":") && strings.HasSuffix(c, ":"):
					aligns = append(aligns, "center")
				case strings.HasSuffix(c, ":"):
					aligns = append(aligns, "right")
				default:
					aligns = append(aligns, "left")
				}
			}
			align := func(k int) string {
				if k < len(aligns) {
					return aligns[k]
				}
				return "left"
			}
			i += 2
			var b strings.Builder
			b.WriteString(`<div class="markdown-table-wrap"><table><thead><tr>`)
			for k, h := range headers {
				fmt.Fprintf(&b, `<th style="text-align:%s">%s</th>`, align(k), r.inline(h))
			}
			b.WriteString(`</tr></thead><tbody>`)
			for i < len(lines) && strings.Contains(lines[i], "|") && !reBlank.MatchString(lines[i]) {
				row := splitCells(lines[i])
				b.WriteString(`<tr>`)
				for k := range headers {
					cell := ""
					if k < len(row) {
						cell = row[k]
					}
					fmt.Fprintf(&b, `<td style="text-align:%s">%s</td>`, align(k), r.inline(cell))
				}
				b.WriteString(`</tr>`)
				i++
			}
			b.WriteString(`</tbody></table></div>`)
			out = append(out, b.String())
			continue
		}
		if m := reListItem.FindStringSubmatch(line); m != nil {
			ordered := reOrdered.MatchString(m[1])
			var items []string
			tasks := false
			for i < len(lines) {
				it := reListItem.FindStringSubmatch(lines[i])
				if it == nil || reOrdered.MatchString(it[1]) != ordered {
					break
				}
				body := it[2]
				if t := reTask.FindStringSubmatch(body); t != nil {
					checked := ""
					if strings.ToLower(t[1]) == "x" {
						checked = " checked"
					}
					items = append(items, `<li class="task-list-item"><input type="checkbox" disabled`+checked+`> `+r.inline(t[2])+`</li>`)
					tasks = true
				} else {
					items = append(items, `<li>`+r.inline(body)+`</li>`)
				}
				i++
			}
			tag, class := "ul", ""
			if ordered {
				tag = "ol"
			}
			if tasks {
				class = ` class="task-list"`
			}
			out = append(out, "<"+tag+class+">"+strings.Join(items, "")+"</"+tag+">")
			continue
		}
		var para []string
		for i < len(lines) && !reBlank.MatchString(lines[i]) && (len(para) == 0 || !isBlockStart(lines, i)) {
			para = append(para, r.inline(lines[i]))
			i++
		}
		if len(para) == 0 {
			para = append(para, r.inline(lines[i]))
			i++
		}
		out = append(out, `<p>`+strings.Join(para, "<br>")+`</p>`)
	}
	return strings.Join(out, "")
}
