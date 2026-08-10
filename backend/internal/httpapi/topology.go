package httpapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"neworigami/internal/store"
)

type topologyNode struct {
	ID                        string `json:"id"`
	Kind                      string `json:"kind"`
	Label                     string `json:"label"`
	Subtitle                  string `json:"subtitle,omitempty"`
	Description               string `json:"description,omitempty"`
	Comment                   string `json:"comment,omitempty"`
	URL                       string `json:"url,omitempty"`
	ThumbnailURL              string `json:"thumbnail_url,omitempty"`
	Date                      string `json:"date,omitempty"`
	Group                     string `json:"group,omitempty"`
	HostID                    string `json:"host_id,omitempty"`
	Weight                    int    `json:"weight,omitempty"`
	Animated                  bool   `json:"animated,omitempty"`
	FrameCount                int    `json:"frame_count,omitempty"`
	DurationMS                int    `json:"duration_ms,omitempty"`
	DefaultLabel              string `json:"default_label,omitempty"`
	DefaultDescription        string `json:"default_description,omitempty"`
	DefaultDate               string `json:"default_date,omitempty"`
	LabelOverridden           bool   `json:"label_overridden"`
	ShowImmediateAssociations bool   `json:"show_immediate_associations"`
}

type topologyEdge struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Target  string `json:"target"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Visible bool   `json:"visible"`
}

type topologyResponse struct {
	Nodes         []topologyNode                 `json:"nodes"`
	Edges         []topologyEdge                 `json:"edges"`
	Stats         map[string]int                 `json:"stats"`
	OrbitGlobals  store.HouseOrbitGlobalSettings `json:"orbit_globals,omitempty"`
	OrbitSettings []store.HouseOrbitSetting      `json:"orbit_settings,omitempty"`
}

type houseSettingsUpdate struct {
	Node         *store.HouseNodeSetting        `json:"node"`
	Edges        []store.HouseEdgeSetting       `json:"edges"`
	OrbitGlobals store.HouseOrbitGlobalSettings `json:"orbit_globals"`
	Orbits       []store.HouseOrbitSetting      `json:"orbits"`
}

var (
	markdownProjectIDLink   = regexp.MustCompile(`(?i)\[\[project:([0-9]+)(?:\|[^\]]+)?\]\]|\]\(/project-id/([0-9]+)(?:[#?)][^)]*)?\)`)
	markdownProjectSlugLink = regexp.MustCompile(`(?i)\[\[project:([a-z0-9][a-z0-9-]*)(?:\|[^\]]+)?\]\]|\]\(/(?:projects|articles)/([a-z0-9][a-z0-9-]*)(?:[#?)][^)]*)?\)`)
)

func topologyProjectKind(projectType string) string {
	switch projectType {
	case store.ProjectTypeCollection:
		return "collection"
	case store.ProjectTypeArtifact:
		return "artifact"
	case store.ProjectTypeDocument:
		return "document"
	case store.ProjectTypeArticle:
		return "article"
	case store.ProjectTypeApplication:
		return "application"
	default:
		return "collection"
	}
}

func topologyMediaID(image store.PublicProjectImage) string {
	if strings.TrimSpace(image.SHA256) != "" {
		return "media:sha256:" + strings.ToLower(strings.TrimSpace(image.SHA256))
	}
	return "media:url:" + image.URL
}

func topologyAssetID(asset store.PublicProjectAsset) string {
	if strings.TrimSpace(asset.SHA256) != "" {
		return "asset:sha256:" + strings.ToLower(strings.TrimSpace(asset.SHA256))
	}
	if strings.TrimSpace(asset.ContentURL) != "" {
		return "asset:url:" + asset.ContentURL
	}
	return "asset:id:" + asset.ID
}

func topologyResourceReferenceCounts(projects []store.PublicProject) map[string]int {
	counts := map[string]int{}
	for _, project := range projects {
		if project.PasswordProtected {
			continue
		}
		for _, image := range project.Images {
			counts[topologyMediaID(image)]++
		}
		for _, asset := range project.Assets {
			if asset.DisplayMode == store.AssetDisplayHidden {
				continue
			}
			counts[topologyAssetID(asset)]++
		}
	}
	return counts
}

func topologyEdgeID(source, target, kind string) string {
	return source + "|" + target + "|" + kind
}

func (s *Server) publicHouseOrbitNodeIDs() map[string]bool {
	valid := map[string]bool{}
	projects := s.store.Projects(false)
	publicProjects := make([]store.PublicProject, 0, len(projects))
	for _, project := range projects {
		publicProjects = append(publicProjects, project.PublishedCopy().Public())
	}
	referenceCounts := topologyResourceReferenceCounts(publicProjects)
	for _, public := range publicProjects {
		if public.Type != store.ProjectTypeArtifact {
			continue
		}
		projectNodeID := "project:" + strconv.FormatInt(public.ID, 10)
		valid[projectNodeID] = true
		if public.PasswordProtected {
			continue
		}
		for _, image := range public.Images {
			id := topologyMediaID(image)
			if referenceCounts[id] == 1 {
				valid[id] = true
			}
		}
		for _, asset := range public.Assets {
			if asset.DisplayMode == store.AssetDisplayHidden {
				continue
			}
			id := topologyAssetID(asset)
			if referenceCounts[id] == 1 {
				valid[id] = true
			}
		}
	}
	return valid
}

func (s *Server) reconcilePublicHouseOrbitSettings() {
	if _, err := s.store.ReconcileHouseOrbitSettings(s.publicHouseOrbitNodeIDs()); err != nil {
		s.config.Logger.Warn("reconcile house orbit settings", "error", err)
	}
}

func (s *Server) houseTopology(w http.ResponseWriter, _ *http.Request) {
	response := s.buildHouseTopology(false, false)
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) houseTopologyAdmin(w http.ResponseWriter, _ *http.Request, _ store.User) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.buildHouseTopology(true, true))
}

func (s *Server) updateHouseTopology(w http.ResponseWriter, r *http.Request, user store.User) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input houseSettingsUpdate
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid house settings")
		return
	}
	current := s.buildHouseTopology(true, true)
	validEdges := make(map[string]topologyEdge, len(current.Edges))
	validNodes := make(map[string]topologyNode, len(current.Nodes))
	for _, edge := range current.Edges {
		validEdges[edge.ID] = edge
	}
	validOrbitNodeIDs := make(map[string]bool, len(current.Nodes))
	for _, node := range current.Nodes {
		validNodes[node.ID] = node
		if node.Kind == "artifact" || node.HostID != "" {
			validOrbitNodeIDs[node.ID] = true
		}
	}
	input.Orbits = store.ReconciledHouseOrbitSettings(input.Orbits, validOrbitNodeIDs)

	if input.Node != nil {
		input.Node.NodeID = strings.TrimSpace(input.Node.NodeID)
		if _, exists := validNodes[input.Node.NodeID]; !exists {
			writeError(w, http.StatusNotFound, "house node not found")
			return
		}
		for _, preference := range input.Edges {
			edge, exists := validEdges[strings.TrimSpace(preference.EdgeID)]
			if !exists || (edge.Source != input.Node.NodeID && edge.Target != input.Node.NodeID) {
				writeError(w, http.StatusUnprocessableEntity, "house association is invalid")
				return
			}
		}
	}

	orbitsByNode := make(map[string]store.HouseOrbitSetting, len(input.Orbits))
	for _, orbit := range input.Orbits {
		node, exists := validNodes[strings.TrimSpace(orbit.NodeID)]
		if !exists {
			writeError(w, http.StatusUnprocessableEntity, "house orbit node is invalid")
			return
		}
		if node.Kind != "artifact" && node.HostID == "" {
			writeError(w, http.StatusUnprocessableEntity, "house orbit node must be an artifact or artifact satellite")
			return
		}
		if strings.TrimSpace(orbit.CompanionID) != "" {
			companion, ok := validNodes[strings.TrimSpace(orbit.CompanionID)]
			if !ok || companion.Kind != "artifact" || node.Kind != "artifact" || companion.ID == node.ID {
				writeError(w, http.StatusUnprocessableEntity, "house binary companion is invalid")
				return
			}
		}
		orbitsByNode[orbit.NodeID] = orbit
	}
	for _, orbit := range input.Orbits {
		if orbit.Mode != "binary" {
			continue
		}
		companion, exists := orbitsByNode[orbit.CompanionID]
		if !exists || companion.Mode != "binary" || companion.CompanionID != orbit.NodeID {
			writeError(w, http.StatusUnprocessableEntity, "binary house orbit must be mirrored on both artifacts")
			return
		}
		if strings.TrimSpace(companion.BinaryName) != strings.TrimSpace(orbit.BinaryName) {
			writeError(w, http.StatusUnprocessableEntity, "binary house orbit name must match on both artifacts")
			return
		}
	}

	if input.Node != nil {
		if err := s.store.SaveHouseSettings(*input.Node, input.Edges); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	if err := s.store.SaveHouseOrbitSettings(input.OrbitGlobals, input.Orbits); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	metadata := map[string]any{"orbits": len(input.Orbits)}
	resourceID := "global"
	if input.Node != nil {
		resourceID = input.Node.NodeID
		metadata["associations"] = len(input.Edges)
	}
	s.audit(user, "update", "house", resourceID, metadata)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.buildHouseTopology(true, true))
}

func (s *Server) buildHouseTopology(includeHidden, includeEditor bool) topologyResponse {
	projects := s.store.Projects(false)
	publicByID := make(map[int64]store.PublicProject, len(projects))
	publicByKey := make(map[string]store.PublicProject, len(projects)*2)
	publicProjects := make([]store.PublicProject, 0, len(projects))
	for _, project := range projects {
		public := project.PublishedCopy().Public()
		publicProjects = append(publicProjects, public)
		publicByID[public.ID] = public
		publicByKey[strings.ToLower(public.ResourceName)] = public
		publicByKey[strings.ToLower(public.Slug)] = public
	}
	referenceCounts := topologyResourceReferenceCounts(publicProjects)

	nodes := map[string]topologyNode{}
	edges := map[string]topologyEdge{}
	addNode := func(node topologyNode) {
		if node.ID == "" || node.Label == "" {
			return
		}
		if existing, ok := nodes[node.ID]; ok {
			if existing.ThumbnailURL == "" && node.ThumbnailURL != "" {
				existing.ThumbnailURL = node.ThumbnailURL
			}
			if node.Weight > existing.Weight {
				existing.Weight = node.Weight
			}
			nodes[node.ID] = existing
			return
		}
		nodes[node.ID] = node
	}
	addEdge := func(source, target, kind, label string) {
		if source == "" || target == "" || source == target {
			return
		}
		id := topologyEdgeID(source, target, kind)
		if _, exists := edges[id]; exists {
			return
		}
		edges[id] = topologyEdge{ID: id, Source: source, Target: target, Kind: kind, Label: label, Visible: true}
	}

	settings := s.store.Settings()
	addNode(topologyNode{
		ID:           "flowerpress",
		Kind:         "flowerpress",
		Label:        "flowerpress",
		Subtitle:     "application",
		Description:  settings.HouseDescription,
		Date:         settings.HouseDate,
		URL:          "/projects",
		ThumbnailURL: "/favicon.ico",
		Weight:       24,
	})

	for _, project := range publicProjects {
		projectNodeID := "project:" + strconv.FormatInt(project.ID, 10)
		kind := topologyProjectKind(project.Type)
		thumbnail := project.ThumbnailURL
		if project.ThumbnailImage != nil && project.ThumbnailImage.PosterURL != "" {
			thumbnail = project.ThumbnailImage.PosterURL
		}
		if strings.TrimSpace(thumbnail) == "" {
			thumbnail = "/flowerpress-default.jpg"
		}
		weight := 4 + len(project.Images) + len(project.Assets) + len(project.RelatedProjectIDs)
		addNode(topologyNode{ID: projectNodeID, Kind: kind, Label: project.Title, Subtitle: project.Type, Description: project.Description, URL: project.LinkURL, ThumbnailURL: thumbnail, Date: project.DateYear, Group: project.Group, Weight: weight})

		isArtifact := project.Type == store.ProjectTypeArtifact
		if !isArtifact {
			addEdge("flowerpress", projectNodeID, "house-member", "held by")
		}

		if project.Group != "" && !isArtifact {
			groupID := "group:" + store.Slugify(project.Group)
			addNode(topologyNode{ID: groupID, Kind: "group", Label: project.Group, Subtitle: "archive group", Weight: 3})
			addEdge(projectNodeID, groupID, "grouped-in", "grouped in")
		}

		if !project.PasswordProtected {
			for _, image := range project.Images {
				mediaID := topologyMediaID(image)
				isArtifactSatellite := isArtifact && referenceCounts[mediaID] == 1
				label := strings.TrimSpace(image.Title)
				if label == "" || strings.EqualFold(label, "untitled") {
					label = "image " + image.ID
				}
				thumbnailURL := image.PosterURL
				if thumbnailURL == "" {
					thumbnailURL = image.URL
				}
				node := topologyNode{ID: mediaID, Kind: "media", Label: label, Subtitle: "image", URL: image.DeepLink, ThumbnailURL: thumbnailURL, Date: image.Date, Weight: 1, Animated: image.Animated, FrameCount: image.FrameCount, DurationMS: image.DurationMS}
				if image.Animated {
					node.Subtitle = "animated image"
				}
				if isArtifactSatellite {
					node.HostID = projectNodeID
				}
				addNode(node)
				if isArtifactSatellite {
					addEdge(projectNodeID, mediaID, "artifact-satellite", "contains")
				} else {
					addEdge(projectNodeID, mediaID, "contains", "contains")
				}
			}
			for _, asset := range project.Assets {
				if asset.DisplayMode == store.AssetDisplayHidden {
					continue
				}
				assetID := topologyAssetID(asset)
				isArtifactSatellite := isArtifact && referenceCounts[assetID] == 1
				kind := "document"
				switch asset.Kind {
				case store.AssetKindAudio:
					kind = "audio"
				case store.AssetKindArchive:
					kind = "archive"
				case store.AssetKindText:
					kind = "text"
				}
				label := strings.TrimSpace(asset.Title)
				if label == "" {
					label = strings.TrimSpace(asset.OriginalName)
				}
				if label == "" {
					label = "file"
				}
				node := topologyNode{ID: assetID, Kind: kind, Label: label, Subtitle: strings.ToUpper(asset.Format), Description: asset.Description, URL: project.LinkURL + "#asset-" + asset.ID, Date: asset.Date, Weight: 1}
				if isArtifactSatellite {
					node.HostID = projectNodeID
				}
				addNode(node)
				if isArtifactSatellite {
					addEdge(projectNodeID, assetID, "artifact-satellite", "contains")
				} else {
					addEdge(projectNodeID, assetID, "contains", "contains")
				}
			}
		}

		if isArtifact {
			continue
		}
		for _, relation := range []struct {
			id    int64
			kind  string
			label string
		}{
			{project.ParentProjectID, "child-of", "child of"},
			{project.PreviousProjectID, "follows", "follows"},
			{project.NextProjectID, "precedes", "precedes"},
		} {
			if target, ok := publicByID[relation.id]; ok && target.Type != store.ProjectTypeArtifact {
				addEdge(projectNodeID, "project:"+strconv.FormatInt(relation.id, 10), relation.kind, relation.label)
			}
		}
		for _, id := range project.RelatedProjectIDs {
			if target, ok := publicByID[id]; ok && target.Type != store.ProjectTypeArtifact {
				addEdge(projectNodeID, "project:"+strconv.FormatInt(id, 10), "related", "related to")
			}
		}
		markdownSource := project.Description + "\n" + project.Text
		for _, match := range markdownProjectIDLink.FindAllStringSubmatch(markdownSource, -1) {
			value := match[1]
			if value == "" {
				value = match[2]
			}
			id, _ := strconv.ParseInt(value, 10, 64)
			if target, ok := publicByID[id]; ok && target.Type != store.ProjectTypeArtifact {
				addEdge(projectNodeID, "project:"+value, "references", "references")
			}
		}
		for _, match := range markdownProjectSlugLink.FindAllStringSubmatch(markdownSource, -1) {
			value := strings.ToLower(match[1])
			if value == "" {
				value = strings.ToLower(match[2])
			}
			if target, ok := publicByKey[value]; ok && target.Type != store.ProjectTypeArtifact {
				addEdge(projectNodeID, "project:"+strconv.FormatInt(target.ID, 10), "references", "references")
			}
		}
	}

	for _, exhibition := range s.store.Exhibitions(false) {
		exhibitionID := "exhibition:" + strconv.FormatInt(exhibition.ID, 10)
		addNode(topologyNode{ID: exhibitionID, Kind: "exhibition", Label: exhibition.Title, Subtitle: "Exhibition", URL: exhibition.LinkURL, Weight: 4 + len(exhibition.Items)})
		addEdge("flowerpress", exhibitionID, "house-member", "held by")
		for _, item := range exhibition.Items {
			project, ok := publicByID[item.Project.ID]
			if !ok || project.Type == store.ProjectTypeArtifact {
				continue
			}
			addEdge("project:"+strconv.FormatInt(item.Project.ID, 10), exhibitionID, "exhibited-in", "exhibited in")
			if item.Image != nil {
				mediaID := topologyMediaID(*item.Image)
				if _, ok := nodes[mediaID]; ok {
					addEdge(mediaID, exhibitionID, "exhibited-in", "exhibited in")
				}
			}
		}
	}

	nodeSettings, edgeSettings := s.store.HouseSettings()
	nodeSettingsByID := make(map[string]store.HouseNodeSetting, len(nodeSettings))
	for _, setting := range nodeSettings {
		nodeSettingsByID[setting.NodeID] = setting
	}
	hiddenEdges := make(map[string]bool, len(edgeSettings))
	for _, setting := range edgeSettings {
		hiddenEdges[setting.EdgeID] = setting.Hidden
	}
	for id, node := range nodes {
		node.ShowImmediateAssociations = true
		if includeEditor {
			node.DefaultLabel = node.Label
			node.DefaultDescription = node.Description
			node.DefaultDate = node.Date
		}
		if setting, ok := nodeSettingsByID[id]; ok {
			if setting.OverrideLabel && setting.Label != "" {
				node.Label = setting.Label
				node.LabelOverridden = true
			}
			if setting.Description != "" {
				node.Description = setting.Description
			}
			if setting.Date != "" {
				node.Date = setting.Date
			}
			node.Comment = setting.Comment
			node.ShowImmediateAssociations = !setting.HideAssociations
		}
		nodes[id] = node
	}

	validOrbitNodeIDs := make(map[string]bool, len(nodes))
	for id, node := range nodes {
		if node.Kind == "artifact" || node.HostID != "" {
			validOrbitNodeIDs[id] = true
		}
	}
	if _, err := s.store.ReconcileHouseOrbitSettings(validOrbitNodeIDs); err != nil {
		s.config.Logger.Warn("reconcile house orbit settings", "error", err)
	}
	orbitGlobals, orbitSettings := s.store.HouseOrbitSettings()
	orbitSettings = store.ReconciledHouseOrbitSettings(orbitSettings, validOrbitNodeIDs)
	response := topologyResponse{Nodes: make([]topologyNode, 0, len(nodes)), Edges: make([]topologyEdge, 0, len(edges)), Stats: map[string]int{}, OrbitGlobals: orbitGlobals, OrbitSettings: append([]store.HouseOrbitSetting(nil), orbitSettings...)}
	for _, node := range nodes {
		response.Nodes = append(response.Nodes, node)
		response.Stats[node.Kind]++
	}
	for id, edge := range edges {
		edge.Visible = !hiddenEdges[id]
		if !edge.Visible && !includeHidden {
			continue
		}
		response.Edges = append(response.Edges, edge)
	}
	sort.Slice(response.Nodes, func(i, j int) bool { return response.Nodes[i].ID < response.Nodes[j].ID })
	sort.Slice(response.Edges, func(i, j int) bool {
		if response.Edges[i].Source != response.Edges[j].Source {
			return response.Edges[i].Source < response.Edges[j].Source
		}
		if response.Edges[i].Target != response.Edges[j].Target {
			return response.Edges[i].Target < response.Edges[j].Target
		}
		return response.Edges[i].Kind < response.Edges[j].Kind
	})
	response.Stats["nodes"] = len(response.Nodes)
	response.Stats["edges"] = len(response.Edges)
	response.Stats["houses"] = s.siteHouseCount(s.store.Projects(includeEditor), s.store.Exhibitions(includeEditor), s.store.ListeningState())
	return response
}

var houseWordPattern = regexp.MustCompile(`(?i)\bhouse\b`)

func houseWordCount(values ...string) int {
	count := 0
	for _, value := range values {
		count += len(houseWordPattern.FindAllString(value, -1))
	}
	return count
}

func (s *Server) siteHouseCount(projects []store.Project, exhibitions []store.PublicExhibition, listening store.ListeningState) int {
	count := 0
	for _, project := range projects {
		count += houseWordCount(project.Title, project.Description, project.Text, project.Group, project.PasswordHint)
		for _, image := range project.Images {
			count += houseWordCount(image.Title, image.Description, image.AltText)
		}
		for _, asset := range project.Assets {
			count += houseWordCount(asset.Title, asset.Description, asset.Creator, asset.OriginalName)
		}
	}
	about := s.store.About()
	count += houseWordCount(about.Text, about.ImageMetadata.Title, about.ImageMetadata.Description, about.ImageMetadata.AltText)
	for _, link := range about.ContactLinks {
		count += houseWordCount(link.Label)
	}
	for _, exhibition := range exhibitions {
		count += houseWordCount(exhibition.Title, exhibition.Text)
		for _, item := range exhibition.Items {
			count += houseWordCount(item.Caption)
		}
	}
	settings := s.store.Settings()
	count += houseWordCount(settings.SiteTitle, settings.Intro, settings.HouseDescription)
	for _, motd := range listening.MOTDs {
		count += houseWordCount(motd.Text)
	}
	count += houseWordCount(listening.Laboratory.LabelText, listening.Laboratory.Prefix, listening.Laboratory.Suffix, listening.Laboratory.CustomTemplate)
	return count
}
