package markdown

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	src := strings.Join([]string{
		"# Title",
		"",
		"Some **bold**, *em*, ~~gone~~, ++under++ and `co<de>`.[^1]",
		"",
		"- [x] done",
		"- [ ] open",
		"",
		"1. one",
		"2. two",
		"",
		"> quoted",
		"",
		"| a | b |",
		"|---|---:|",
		"| 1 | 2 |",
		"",
		"::: image photo-1",
		"",
		"see [[article:beta]], [[project:gone|the gone one]] and [[image:photo-1|the photo]]",
		"",
		"[^1]: a note",
	}, "\n")
	out := Render(src, Options{
		Images:     map[string]Image{"photo-1": {Src: "/m/abc/w1280", Alt: "a photo", Caption: "a *caption*"}},
		References: map[string]Reference{"beta": {URL: "/articles/beta", Title: "Beta"}, "gone": {Hidden: true}},
		URL:        func(u string) string { return "." + u + ".html" },
	})
	for _, want := range []string{
		`<h1 id="title">Title<a class="heading-anchor" href="#title"`,
		`<strong>bold</strong>`, `<em>em</em>`, `<del>gone</del>`, `<u>under</u>`, `<code>co&lt;de&gt;</code>`,
		`<ul class="task-list"><li class="task-list-item"><input type="checkbox" disabled checked> done</li>`,
		`<ol><li>one</li><li>two</li></ol>`, `<blockquote><p>quoted</p></blockquote>`,
		`<td style="text-align:right">2</td>`,
		`<figure id="image-photo-1" class="article-inline-image article-inline-image--center"><img src="/m/abc/w1280"`,
		`<figcaption>a <em>caption</em></figcaption>`,
		`<a href="./articles/beta.html">Beta</a>`,
		`the gone one and`,
		`<a href="#image-photo-1">the photo</a>`,
		`<li id="fn-1">a note`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "projects/gone") {
		t.Error("a hidden reference became a link")
	}
}

func TestRenderIsSafe(t *testing.T) {
	out := Render(`<script>alert(1)</script> [x](javascript:alert(1)) ![y](data:text/html,1) [z](/ok) <img onerror=1>`, Options{})
	for _, bad := range []string{"<script", "javascript:", "data:text", "<img onerror"} {
		if strings.Contains(out, bad) {
			t.Errorf("unsafe %q survived: %s", bad, out)
		}
	}
	if !strings.Contains(out, `<a href="#">x</a>`) || !strings.Contains(out, `<a href="/ok"`) {
		t.Errorf("links: %s", out)
	}
}
