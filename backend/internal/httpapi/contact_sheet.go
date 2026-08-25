package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/store"
)

type contactSheetOptions struct {
	Preset          string
	Format          string
	Page            string
	Orientation     string
	Columns         int
	Fit             string
	Labels          map[string]bool
	Background      string
	Spacing         string
	ImageOrder      []string
	ImageIDs        map[string]bool
	PageName        string
	Title           string
	Subtitle        string
	PageNumbers     bool
	Margin          string
	AnnotationLines int
}

func parseContactSheetOptions(r *http.Request) contactSheetOptions {
	q := r.URL.Query()
	options := contactSheetOptions{
		Preset: strings.ToLower(strings.TrimSpace(q.Get("preset"))), Format: strings.ToLower(strings.TrimSpace(q.Get("format"))),
		Page: strings.ToLower(strings.TrimSpace(q.Get("page"))), Orientation: strings.ToLower(strings.TrimSpace(q.Get("orientation"))),
		Fit: strings.ToLower(strings.TrimSpace(q.Get("fit"))), Background: strings.ToLower(strings.TrimSpace(q.Get("background"))),
		Spacing: strings.ToLower(strings.TrimSpace(q.Get("spacing"))), Labels: map[string]bool{}, ImageIDs: map[string]bool{},
	}
	options.PageName = strings.TrimSpace(q.Get("page_name"))
	options.Title = strings.TrimSpace(q.Get("title"))
	options.Subtitle = strings.TrimSpace(q.Get("subtitle"))
	options.PageNumbers = q.Get("page_numbers") == "1" || strings.EqualFold(q.Get("page_numbers"), "true")
	options.Margin = strings.ToLower(strings.TrimSpace(q.Get("margin")))
	if options.Preset == "" {
		options.Preset = "sequence"
	}
	if options.Format != "pdf" {
		options.Format = "jpg"
	}
	if options.Page != "a4" && options.Page != "a3" {
		options.Page = "letter"
	}
	if options.Orientation != "portrait" {
		options.Orientation = "landscape"
	}
	if options.Fit != "crop" {
		options.Fit = "contain"
	}
	if options.Background != "black" && options.Background != "transparent" {
		options.Background = "white"
	}
	if options.Spacing != "compact" && options.Spacing != "generous" {
		options.Spacing = "standard"
	}
	if options.Margin != "edge" && options.Margin != "wide" {
		options.Margin = "print"
	}
	annotationLines, _ := strconv.Atoi(q.Get("annotation_lines"))
	if annotationLines < 0 || annotationLines > 8 {
		annotationLines = 0
	}
	options.AnnotationLines = annotationLines
	columns, _ := strconv.Atoi(q.Get("columns"))
	if columns < 2 || columns > 8 {
		columns = 4
	}
	options.Columns = columns
	for _, label := range strings.Split(q.Get("labels"), ",") {
		label = strings.ToLower(strings.TrimSpace(label))
		switch label {
		case "number", "title", "date", "filename", "dimensions":
			options.Labels[label] = true
		}
	}
	if len(options.Labels) == 0 {
		options.Labels["number"], options.Labels["title"], options.Labels["date"] = true, true, true
	}
	seenImages := map[string]bool{}
	for _, id := range strings.Split(q.Get("images"), ",") {
		if id = strings.TrimSpace(id); id != "" && !seenImages[id] {
			seenImages[id] = true
			options.ImageIDs[id] = true
			options.ImageOrder = append(options.ImageOrder, id)
		}
	}
	return options
}

func applyContactSheetPreset(options *contactSheetOptions) {
	switch options.Preset {
	case "darkroom":
		if options.Columns == 4 {
			options.Columns = 6
		}
		options.Background = "black"
		options.Spacing = "compact"
		options.Labels = map[string]bool{"number": true}
	case "archive":
		if options.Columns == 4 {
			options.Columns = 3
		}
		options.Labels["number"], options.Labels["title"], options.Labels["date"], options.Labels["filename"], options.Labels["dimensions"] = true, true, true, true, true
	case "review":
		if options.Columns == 4 {
			options.Columns = 3
		}
		options.Spacing = "generous"
		options.Labels["number"], options.Labels["title"] = true, true
	case "study":
		if options.Columns > 3 {
			options.Columns = 3
		}
		options.Spacing = "generous"
		options.Labels["number"], options.Labels["title"] = true, true
	default:
		options.Preset = "sequence"
	}
}

func sheetPalette(background string) (string, string) {
	if background == "black" {
		return "#111111", "#f7f7f7"
	}
	return "white", "black"
}

func contactSheetLabel(image store.ProjectImage, index int, options contactSheetOptions, absolutePath string) string {
	lines := make([]string, 0, 8)
	if options.Labels["number"] {
		lines = append(lines, fmt.Sprintf("%02d", index+1))
	}
	if options.Labels["title"] {
		title := strings.TrimSpace(image.Title)
		if title == "" {
			title = "untitled"
		}
		lines = append(lines, title)
	}
	if options.Labels["date"] && strings.TrimSpace(image.Date) != "" {
		lines = append(lines, strings.TrimSpace(image.Date))
	}
	if options.Labels["filename"] {
		lines = append(lines, filepath.Base(image.Path))
	}
	if options.Labels["dimensions"] {
		width, height := image.Width, image.Height
		if width <= 0 || height <= 0 {
			width, height, _ = inspectImageFile(absolutePath)
		}
		if width > 0 && height > 0 {
			lines = append(lines, fmt.Sprintf("%d × %d", width, height))
		}
	}
	annotationLines := options.AnnotationLines
	if options.Preset == "review" && annotationLines == 0 {
		annotationLines = 2
	}
	for line := 0; line < annotationLines; line++ {
		lines = append(lines, "____________________")
	}
	return strings.Join(lines, "\n")
}

func (s *Server) contactSheet(w http.ResponseWriter, r *http.Request) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	if !s.assetAccess(r, project) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	display := project
	_, owner := s.currentUser(r)
	if !owner {
		display = project.PublishedCopy()
	}
	photographic := display.Type == store.ProjectTypePhotographic
	switch display.PresentationProfile {
	case store.PresentationSlideshow, store.PresentationVertical, store.PresentationGrid, store.PresentationField, store.PresentationContactSheet:
		photographic = true
	}
	if !photographic {
		writeError(w, http.StatusUnprocessableEntity, "contact sheets are available for photographic project presentations only")
		return
	}
	options := parseContactSheetOptions(r)
	applyContactSheetPreset(&options)
	images := s.store.ProjectContentImages(project.ID, !owner)
	if len(images) == 0 {
		images = append([]store.ProjectImage(nil), display.Images...)
	}
	if len(options.ImageOrder) > 0 {
		byID := make(map[string]store.ProjectImage, len(images))
		for _, image := range images {
			byID[image.ID] = image
		}
		selected := make([]store.ProjectImage, 0, len(options.ImageOrder))
		for _, id := range options.ImageOrder {
			if image, exists := byID[id]; exists {
				selected = append(selected, image)
			}
		}
		images = selected
	}
	if options.Preset == "study" && len(images) > 3 {
		images = images[:3]
	}
	if len(images) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "project has no selected images")
		return
	}
	binary := magickBinary()
	if binary == "" {
		writeError(w, http.StatusServiceUnavailable, "contact sheet processor unavailable")
		return
	}
	output, width, height, err := s.renderContactSheet(binary, display, images, options)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "contact sheet generation failed: "+err.Error())
		return
	}
	defer os.Remove(output)
	filename := display.ResourceKey() + "-" + options.Preset + "-contact-sheet"
	disposition := "attachment"
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("disposition")), "inline") {
		disposition = "inline"
		w.Header().Set("Cache-Control", "no-store")
	}
	if options.Format == "pdf" {
		contents, err := os.ReadFile(output)
		if err != nil {
			s.internalError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, filename+".pdf"))
		pageWidth, pageHeight := contactSheetPage(options.Page, options.Orientation)
		if err := writeJPEGAsPDF(w, contents, width, height, pageWidth, pageHeight); err != nil {
			s.internalError(w, err)
		}
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, filename+".jpg"))
	http.ServeFile(w, r, output)
}

func (s *Server) renderContactSheet(binary string, project store.Project, images []store.ProjectImage, options contactSheetOptions) (string, int, int, error) {
	tempDir, err := os.MkdirTemp("", "neworigami-contact-sheet-*")
	if err != nil {
		return "", 0, 0, err
	}
	defer os.RemoveAll(tempDir)
	background, foreground := sheetPalette(options.Background)
	font := contactSheetFont(binary)
	cellWidth, cellHeight := 420, 320
	if options.Preset == "archive" || options.Preset == "review" {
		cellWidth, cellHeight = 460, 340
	}
	if options.Preset == "study" {
		cellWidth, cellHeight = 640, 480
	}
	tiles := make([]string, 0, len(images))
	for index, image := range images {
		source := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(image.Path))
		if _, err := os.Stat(source); err != nil {
			return "", 0, 0, fmt.Errorf("%s is missing", filepath.Base(image.Path))
		}
		tile := filepath.Join(tempDir, fmt.Sprintf("tile-%04d.jpg", index))
		args := []string{source, "-auto-orient"}
		if options.Fit == "crop" {
			args = append(args, "-thumbnail", fmt.Sprintf("%dx%d^", cellWidth, cellHeight), "-gravity", "center", "-extent", fmt.Sprintf("%dx%d", cellWidth, cellHeight))
		} else {
			args = append(args, "-thumbnail", fmt.Sprintf("%dx%d>", cellWidth, cellHeight), "-background", background, "-gravity", "center", "-extent", fmt.Sprintf("%dx%d", cellWidth, cellHeight))
		}
		args = append(args, "-quality", "92", tile)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		out, commandErr := exec.CommandContext(ctx, binary, args...).CombinedOutput()
		cancel()
		if commandErr != nil {
			return "", 0, 0, errors.New(strings.TrimSpace(string(out)))
		}
		tiles = append(tiles, tile)
	}
	gapX, gapY := 18, 40
	switch options.Spacing {
	case "compact":
		gapX, gapY = 8, 24
	case "generous":
		gapX, gapY = 34, 70
	}
	grid := filepath.Join(tempDir, "grid.jpg")
	args := []string{"montage"}
	if font != "" {
		args = append(args, "-font", font)
	}
	args = append(args, "-pointsize", "15", "-background", background, "-fill", foreground, "-stroke", "none", "-tile", fmt.Sprintf("%dx", options.Columns), "-geometry", fmt.Sprintf("+%d+%d", gapX, gapY))
	for index, tile := range tiles {
		absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(images[index].Path))
		label := contactSheetLabel(images[index], index, options, absolute)
		if font == "" {
			label = ""
		}
		args = append(args, "-label", label, tile)
	}
	args = append(args, grid)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	out, commandErr := exec.CommandContext(ctx, binary, args...).CombinedOutput()
	cancel()
	if commandErr != nil {
		return "", 0, 0, errors.New(strings.TrimSpace(string(out)))
	}

	final, err := os.CreateTemp("", "neworigami-contact-*.jpg")
	if err != nil {
		return "", 0, 0, err
	}
	final.Close()
	if font != "" {
		title := strings.TrimSpace(options.Title)
		if title == "" {
			title = project.Title
		}
		pageName := strings.TrimSpace(options.PageName)
		if pageName == "" {
			pageName = "new origami."
			if s.store != nil {
				pageName = s.store.Settings().SiteTitle
			}
		}
		heading := pageName + "\n" + title
		if subtitle := strings.TrimSpace(options.Subtitle); subtitle != "" {
			heading += "\n" + subtitle
		} else {
			heading += " / " + strings.ReplaceAll(options.Preset, "-", " ")
		}
		footer := fmt.Sprintf("%d images · generated %s", len(images), time.Now().Format("2006-01-02"))
		if options.PageNumbers {
			footer = "page 1 / 1 · " + footer
		}
		borderX, borderY := 48, 78
		switch options.Margin {
		case "edge":
			borderX, borderY = 24, 48
		case "wide":
			borderX, borderY = 86, 112
		}
		args = []string{grid, "-bordercolor", background, "-border", fmt.Sprintf("%dx%d", borderX, borderY), "-font", font, "-fill", foreground, "-pointsize", "22", "-gravity", "northwest", "-annotate", "+24+20", heading, "-pointsize", "13", "-gravity", "southeast", "-annotate", "+24+22", footer, "-quality", "92", final.Name()}
		ctx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
		out, commandErr = exec.CommandContext(ctx, binary, args...).CombinedOutput()
		cancel()
		if commandErr != nil {
			os.Remove(final.Name())
			return "", 0, 0, errors.New(strings.TrimSpace(string(out)))
		}
	} else if err := copyFilePath(grid, final.Name()); err != nil {
		os.Remove(final.Name())
		return "", 0, 0, err
	}
	finalPath := final.Name()
	pageWidth, pageHeight := contactSheetPagePixels(options.Page, options.Orientation)
	pageBackground := background
	if options.Background == "transparent" {
		pageBackground = "white"
	}
	pageFile, err := os.CreateTemp("", "neworigami-contact-page-*.jpg")
	if err != nil {
		os.Remove(finalPath)
		return "", 0, 0, err
	}
	pagePath := pageFile.Name()
	pageFile.Close()
	availableWidth, availableHeight := pageWidth-72, pageHeight-72
	args = []string{finalPath, "-resize", fmt.Sprintf("%dx%d>", availableWidth, availableHeight), "-background", pageBackground, "-gravity", "center", "-extent", fmt.Sprintf("%dx%d", pageWidth, pageHeight), "-quality", "92", pagePath}
	ctx, cancel = context.WithTimeout(context.Background(), 45*time.Second)
	out, commandErr = exec.CommandContext(ctx, binary, args...).CombinedOutput()
	cancel()
	if commandErr != nil {
		os.Remove(finalPath)
		os.Remove(pagePath)
		return "", 0, 0, errors.New(strings.TrimSpace(string(out)))
	}
	os.Remove(finalPath)
	finalPath = pagePath
	contents, err := os.ReadFile(finalPath)
	if err != nil {
		os.Remove(finalPath)
		return "", 0, 0, err
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(contents))
	if err != nil {
		os.Remove(finalPath)
		return "", 0, 0, err
	}
	return finalPath, config.Width, config.Height, nil
}

func copyFilePath(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func contactSheetPagePixels(page, orientation string) (int, int) {
	width, height := 1275, 1650
	switch page {
	case "a4":
		width, height = 1240, 1754
	case "a3":
		width, height = 1754, 2480
	}
	if orientation == "landscape" {
		return height, width
	}
	return width, height
}

func contactSheetPage(page, orientation string) (float64, float64) {
	var width, height float64
	switch page {
	case "a4":
		width, height = 595, 842
	case "a3":
		width, height = 842, 1191
	default:
		width, height = 612, 792
	}
	if orientation == "landscape" {
		return height, width
	}
	return width, height
}

func writeJPEGAsPDF(w io.Writer, image []byte, width, height int, pageSize ...float64) error {
	pageWidth, pageHeight := 842.0, 595.0
	if len(pageSize) >= 2 {
		pageWidth, pageHeight = pageSize[0], pageSize[1]
	}
	if width <= 0 || height <= 0 || len(image) == 0 {
		return errors.New("invalid contact sheet image")
	}
	margin := 24.0
	scale := min((pageWidth-2*margin)/float64(width), (pageHeight-2*margin)/float64(height))
	displayWidth, displayHeight := float64(width)*scale, float64(height)*scale
	x, y := (pageWidth-displayWidth)/2, (pageHeight-displayHeight)/2
	content := fmt.Sprintf("q %.3f 0 0 %.3f %.3f %.3f cm /Im0 Do Q", displayWidth, displayHeight, x, y)
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, 6)
	writeObject := func(number int, body []byte) {
		offsets[number] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n", number)
		pdf.Write(body)
		pdf.WriteString("\nendobj\n")
	}
	writeObject(1, []byte("<< /Type /Catalog /Pages 2 0 R >>"))
	writeObject(2, []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"))
	writeObject(3, []byte(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>", pageWidth, pageHeight)))
	imageBody := bytes.NewBuffer(nil)
	fmt.Fprintf(imageBody, "<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", width, height, len(image))
	imageBody.Write(image)
	imageBody.WriteString("\nendstream")
	writeObject(4, imageBody.Bytes())
	writeObject(5, []byte(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)))
	xref := pdf.Len()
	pdf.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for number := 1; number <= 5; number++ {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offsets[number])
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	_, err := w.Write(pdf.Bytes())
	return err
}
