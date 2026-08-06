package httpapi

import (
	"encoding/json"
	"fmt"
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
	Nodes []topologyNode `json:"nodes"`
	Edges []topologyEdge `json:"edges"`
	Stats map[string]int `json:"stats"`
}

type houseSettingsUpdate struct {
	Node  store.HouseNodeSetting   `json:"node"`
	Edges []store.HouseEdgeSetting `json:"edges"`
}

var (
	markdownProjectIDLink   = regexp.MustCompile(`(?i)\[\[project:([0-9]+)(?:\|[^\]]+)?\]\]|\]\(/project-id/([0-9]+)(?:[#?)][^)]*)?\)`)
	markdownProjectSlugLink = regexp.MustCompile(`(?i)\[\[project:([a-z0-9][a-z0-9-]*)(?:\|[^\]]+)?\]\]|\]\(/projects/([a-z0-9][a-z0-9-]*)(?:[#?)][^)]*)?\)`)
)

func topologyProjectKind(projectType string) string {
	switch projectType {
	case store.ProjectTypeCollection:
		return "collection"
	case store.ProjectTypeArtifact:
		return "artifact"
	default:
		return "article"
	}
}

func topologyMediaID(image store.PublicProjectImage) string {
	if strings.TrimSpace(image.SHA256) != "" {
		return "media:sha256:" + strings.ToLower(strings.TrimSpace(image.SHA256))
	}
	return "media:url:" + image.URL
}

func topologyEdgeID(source, target, kind string) string {
	return source + "|" + target + "|" + kind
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
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input houseSettingsUpdate
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid house settings")
		return
	}
	current := s.buildHouseTopology(true, true)
	nodeExists := false
	validEdges := make(map[string]topologyEdge, len(current.Edges))
	for _, node := range current.Nodes {
		if node.ID == strings.TrimSpace(input.Node.NodeID) {
			nodeExists = true
			break
		}
	}
	for _, edge := range current.Edges {
		validEdges[edge.ID] = edge
	}
	if !nodeExists {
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
	if err := s.store.SaveHouseSettings(input.Node, input.Edges); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "update", "house-node", input.Node.NodeID, map[string]any{"associations": len(input.Edges)})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.buildHouseTopology(true, true))
}

func (s *Server) buildHouseTopology(includeHidden, includeEditor bool) topologyResponse {
	projects := s.store.Projects(false)
	publicByID := make(map[int64]store.PublicProject, len(projects))
	publicByKey := make(map[string]store.PublicProject, len(projects)*2)
	for _, project := range projects {
		public := project.PublishedCopy().Public()
		publicByID[public.ID] = public
		publicByKey[strings.ToLower(public.ResourceName)] = public
		publicByKey[strings.ToLower(public.Slug)] = public
	}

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

	for _, project := range publicByID {
		projectNodeID := "project:" + strconv.FormatInt(project.ID, 10)
		kind := topologyProjectKind(project.Type)
		thumbnail := project.ThumbnailURL
		if project.ThumbnailImage != nil && project.ThumbnailImage.PosterURL != "" {
			thumbnail = project.ThumbnailImage.PosterURL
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
				if isArtifact {
					mediaID = fmt.Sprintf("artifact-media:%d:%s", project.ID, image.ID)
				}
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
				if isArtifact {
					node.HostID = projectNodeID
				}
				addNode(node)
				if isArtifact {
					addEdge(projectNodeID, mediaID, "artifact-satellite", "contains")
				} else {
					addEdge(projectNodeID, mediaID, "contains", "contains")
				}
			}
			for _, asset := range project.Assets {
				if asset.DisplayMode == store.AssetDisplayHidden {
					continue
				}
				assetID := fmt.Sprintf("asset:%d:%s", project.ID, asset.ID)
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
				if isArtifact {
					node.HostID = projectNodeID
				}
				addNode(node)
				if isArtifact {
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
			if setting.Label != "" {
				node.Label = setting.Label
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

	response := topologyResponse{Nodes: make([]topologyNode, 0, len(nodes)), Edges: make([]topologyEdge, 0, len(edges)), Stats: map[string]int{}}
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
	return response
}
