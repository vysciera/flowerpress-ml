package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

func (s *Server) routes() {
	m := s.mux
	// Machine endpoints and site files.
	m.HandleFunc("GET /healthz", s.healthz)
	m.HandleFunc("GET /readyz", s.readyz)
	m.HandleFunc("GET /robots.txt", s.robots)
	m.HandleFunc("GET /sitemap.xml", s.sitemap)
	m.HandleFunc("GET /feed.xml", s.feed)
	m.HandleFunc("GET /site.webmanifest", s.manifest)
	m.HandleFunc("GET /favicon.ico", s.favicon)
	m.HandleFunc("GET /m/{sha}/{name}", s.serveBytes)

	// Session.
	m.HandleFunc("GET /api/session", s.public(s.session))
	m.HandleFunc("POST /api/setup", s.public(s.setup))
	m.HandleFunc("POST /api/setup/import", s.public(s.startImport))
	m.HandleFunc("GET /api/setup/import", s.public(s.importStatus))
	m.HandleFunc("POST /api/login", s.public(s.login))
	m.HandleFunc("POST /api/logout", s.public(s.logout))
	m.HandleFunc("POST /api/recover", s.public(s.recoverAccount))
	m.HandleFunc("PUT /api/account", s.owner(s.updateAccount))

	// The Witness.
	m.HandleFunc("GET /api/w/nodes", s.public(s.witnessList))
	m.HandleFunc("GET /api/w/nodes/{ref}", s.public(s.witnessNode))
	m.HandleFunc("POST /api/w/nodes/{ref}/unlock", s.public(s.witnessUnlock))
	m.HandleFunc("GET /api/w/site", s.public(s.witnessSite))
	m.HandleFunc("GET /api/w/about", s.public(s.witnessAbout))
	m.HandleFunc("GET /api/w/house", s.public(s.witnessHouse))
	m.HandleFunc("GET /api/w/listening", s.public(s.witnessListening))

	// The Sovereign: nodes, edges, labels.
	m.HandleFunc("GET /api/nodes", s.owner(s.listNodes))
	m.HandleFunc("POST /api/nodes", s.owner(s.createNode))
	m.HandleFunc("GET /api/nodes/{id}", s.owner(s.getNode))
	m.HandleFunc("PUT /api/nodes/{id}", s.owner(s.updateNode))
	m.HandleFunc("DELETE /api/nodes/{id}", s.owner(s.deleteNode))
	m.HandleFunc("POST /api/nodes/{id}/publish", s.owner(s.lifecycle("publish")))
	m.HandleFunc("POST /api/nodes/{id}/unpublish", s.owner(s.lifecycle("unpublish")))
	m.HandleFunc("POST /api/nodes/{id}/archive", s.owner(s.lifecycle("archive")))
	m.HandleFunc("PUT /api/nodes/{id}/contents", s.owner(s.setContents))
	m.HandleFunc("PUT /api/nodes/{id}/links", s.owner(s.setLinks))
	m.HandleFunc("GET /api/nodes/{id}/preview", s.owner(s.preview))
	m.HandleFunc("GET /api/nodes/{id}/revisions", s.owner(s.listRevisions))
	m.HandleFunc("GET /api/nodes/{id}/revisions/{n}", s.owner(s.getRevision))
	m.HandleFunc("POST /api/nodes/{id}/revisions/{n}/restore", s.owner(s.restoreRevision))
	m.HandleFunc("GET /api/nodes/{id}/review-links", s.owner(s.listReviewLinks))
	m.HandleFunc("POST /api/nodes/{id}/review-links", s.owner(s.createReviewLink))
	m.HandleFunc("DELETE /api/nodes/{id}/review-links/{link}", s.owner(s.revokeReviewLink))
	m.HandleFunc("GET /api/edges", s.owner(s.listEdges))
	m.HandleFunc("POST /api/edges", s.owner(s.createEdge))
	m.HandleFunc("PUT /api/edges/{id}", s.owner(s.updateEdge))
	m.HandleFunc("DELETE /api/edges/{id}", s.owner(s.deleteEdge))
	m.HandleFunc("GET /api/labels", s.owner(s.listLabels))
	m.HandleFunc("POST /api/labels/rename", s.owner(s.renameLabel))

	// Media.
	m.HandleFunc("POST /api/materials", s.owner(s.upload))
	m.HandleFunc("GET /api/materials", s.owner(s.listMaterials))
	m.HandleFunc("GET /api/materials/{sha}", s.owner(s.getMaterial))
	m.HandleFunc("PATCH /api/materials/{sha}", s.owner(s.patchMaterial))
	m.HandleFunc("DELETE /api/materials/{sha}", s.owner(s.deleteMaterial))
	m.HandleFunc("POST /api/materials/{sha}/render", s.owner(s.rerender))

	// Settings.
	m.HandleFunc("GET /api/settings/site", s.owner(s.getSiteSettings))
	m.HandleFunc("PUT /api/settings/site", s.owner(s.putSiteSettings))
	m.HandleFunc("GET /api/settings/about", s.owner(s.getAbout))
	m.HandleFunc("PUT /api/settings/about", s.owner(s.putAbout))
	m.HandleFunc("POST /api/settings/about/publish", s.owner(s.publishAbout))
	m.HandleFunc("GET /api/settings/house", s.owner(s.getHouseSettings))
	m.HandleFunc("PUT /api/settings/house", s.owner(s.putHouseSettings))
	m.HandleFunc("GET /api/settings/listening", s.owner(s.getListening))
	m.HandleFunc("PUT /api/settings/listening", s.owner(s.putListening))
	m.HandleFunc("GET /api/settings/contact-sheet", s.owner(s.getContactSheetPresets))
	m.HandleFunc("PUT /api/settings/contact-sheet", s.owner(s.putContactSheetPresets))
	m.HandleFunc("POST /api/listening/refresh", s.owner(s.refreshListening))
	m.HandleFunc("POST /api/listening/publish", s.owner(s.publishListening))

	// Operations.
	m.HandleFunc("GET /api/backups", s.owner(s.listBackups))
	m.HandleFunc("POST /api/backups", s.owner(s.createBackup))
	m.HandleFunc("GET /api/export", s.export)
	m.HandleFunc("GET /api/export/static", s.staticExport)
	m.HandleFunc("GET /api/health/archive", s.owner(s.archiveHealth))
	m.HandleFunc("POST /api/health/gc", s.owner(s.collectGarbage))
	m.HandleFunc("GET /api/audit", s.owner(s.auditLog))
	m.HandleFunc("GET /api/operations", s.owner(s.listOperations))
	m.HandleFunc("POST /api/operations/maintenance", s.owner(s.startMaintenance))
	m.HandleFunc("POST /api/operations/repair", s.owner(s.startRepair))
	m.HandleFunc("POST /api/operations/rehearsal", s.owner(s.startRehearsal))
	m.HandleFunc("POST /api/operations/rehearsal/export", s.owner(s.startExportRehearsal))

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "API route not found")
	})
	m.HandleFunc("/uploads/", http.NotFound) // v81's static uploads server is gone for good
	m.HandleFunc("/", s.serveFrontend)
}

// serveFrontend serves built assets, and the SPA shell for every other GET.
func (s *Server) serveFrontend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.cfg.Development && s.cfg.DevFrontendURL != "" && !strings.HasPrefix(r.URL.Path, "/assets/") {
		http.Redirect(w, r, strings.TrimRight(s.cfg.DevFrontendURL, "/")+r.URL.RequestURI(), http.StatusTemporaryRedirect)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name != "" && name != "index.html" && s.web != nil {
		if info, err := fs.Stat(s.web, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, s.web, name)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
	}
	s.serveStatic(w, r, "index.html")
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request, name string) {
	if s.web == nil {
		if name == "index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><title>flowerpress</title><p>The frontend isn't built into this binary.</p>"))
			return
		}
		http.NotFound(w, r)
		return
	}
	if name == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.web, name)
}
