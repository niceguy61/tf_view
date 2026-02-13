package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tf_view/internal/model"
	"tf_view/internal/parser"
	"tf_view/internal/store"
)

const maxUploadBytes = 20 * 1024 * 1024

type Server struct {
	parser         *parser.Parser
	store          *store.Memory
	defaultScanDir string
}

func New(p *parser.Parser, s *store.Memory, defaultScanDir string) *Server {
	defaultScanDir = strings.TrimSpace(defaultScanDir)
	if defaultScanDir == "" {
		defaultScanDir = "/app/terraform"
	}
	return &Server{parser: p, store: s, defaultScanDir: defaultScanDir}
}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/upload", s.handleUpload)
	mux.HandleFunc("/api/v1/scan", s.handleScan)
	mux.HandleFunc("/api/v1/graph", s.handleGraph)
	mux.HandleFunc("/api/v1/modules", s.handleModules)
	mux.HandleFunc("/api/v1/modules/", s.handleModuleGraph)
	mux.HandleFunc("/api/v1/dependencies", s.handleDependencies)
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file field is required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	buf, err := readAllLimited(file, maxUploadBytes)
	if err != nil {
		http.Error(w, "failed to read upload", http.StatusBadRequest)
		return
	}

	graph, err := s.parser.ParseBytes(buf, "upload")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	sessionID := randomID()
	s.store.Save(store.Session{ID: sessionID, Graph: graph, CreatedAt: time.Now()})
	writeJSON(w, map[string]any{"sessionId": sessionID, "meta": graph.Meta})
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	writeJSON(w, session.Graph)
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	dir := strings.TrimSpace(r.URL.Query().Get("dir"))
	if dir == "" {
		dir = s.defaultScanDir
	}

	graph, err := s.parser.ParseTerraformDir(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	sessionID := randomID()
	s.store.Save(store.Session{ID: sessionID, Graph: graph, CreatedAt: time.Now()})
	writeJSON(w, map[string]any{"sessionId": sessionID, "meta": graph.Meta})
}

func (s *Server) handleModules(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"modules": session.Graph.Modules})
}

func (s *Server) handleModuleGraph(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	prefix := "/api/v1/modules/"
	if !strings.HasPrefix(r.URL.Path, prefix) || !strings.HasSuffix(r.URL.Path, "/graph") {
		http.NotFound(w, r)
		return
	}
	moduleID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, prefix), "/graph")
	moduleID = strings.Trim(moduleID, "/")
	if moduleID == "" {
		http.Error(w, "module id is required", http.StatusBadRequest)
		return
	}

	graph := filterModuleGraph(session.Graph, moduleID)
	writeJSON(w, graph)
}

func (s *Server) handleDependencies(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	nodeID := r.URL.Query().Get("nodeId")
	if nodeID == "" {
		http.Error(w, "nodeId is required", http.StatusBadRequest)
		return
	}
	direction := r.URL.Query().Get("direction")
	if direction == "" {
		direction = "downstream"
	}
	depth, _ := strconv.Atoi(r.URL.Query().Get("depth"))
	if depth <= 0 {
		depth = 1
	}

	graph := dependencySubgraph(session.Graph, nodeID, direction, depth)
	writeJSON(w, graph)
}

func (s *Server) getSession(r *http.Request) (store.Session, bool) {
	return s.store.Get(r.URL.Query().Get("sessionId"))
}

func filterModuleGraph(g model.Graph, moduleID string) model.Graph {
	nodes := make([]model.Node, 0)
	lookup := map[string]struct{}{}
	for _, n := range g.Nodes {
		if n.ModulePath == moduleID {
			nodes = append(nodes, n)
			lookup[n.ID] = struct{}{}
		}
	}
	edges := make([]model.Edge, 0)
	for _, e := range g.Edges {
		_, okS := lookup[e.Source]
		_, okT := lookup[e.Target]
		if okS && okT {
			edges = append(edges, e)
		}
	}
	mods := make([]model.Module, 0)
	for _, m := range g.Modules {
		if m.Path == moduleID {
			mods = append(mods, m)
		}
	}
	return model.Graph{Modules: mods, Nodes: nodes, Edges: edges, Meta: g.Meta}
}

func dependencySubgraph(g model.Graph, nodeID, direction string, depth int) model.Graph {
	adj := map[string][]string{}
	rev := map[string][]string{}
	for _, e := range g.Edges {
		adj[e.Source] = append(adj[e.Source], e.Target)
		rev[e.Target] = append(rev[e.Target], e.Source)
	}
	seen := map[string]struct{}{nodeID: {}}
	frontier := []string{nodeID}
	for i := 0; i < depth; i++ {
		next := []string{}
		for _, cur := range frontier {
			var neighbors []string
			if direction == "upstream" {
				neighbors = rev[cur]
			} else {
				neighbors = adj[cur]
			}
			for _, nb := range neighbors {
				if _, ok := seen[nb]; ok {
					continue
				}
				seen[nb] = struct{}{}
				next = append(next, nb)
			}
		}
		frontier = next
		if len(frontier) == 0 {
			break
		}
	}

	nodes := []model.Node{}
	for _, n := range g.Nodes {
		if _, ok := seen[n.ID]; ok {
			nodes = append(nodes, n)
		}
	}
	edges := []model.Edge{}
	for _, e := range g.Edges {
		_, okS := seen[e.Source]
		_, okT := seen[e.Target]
		if okS && okT {
			edges = append(edges, e)
		}
	}
	return model.Graph{Modules: g.Modules, Nodes: nodes, Edges: edges, Meta: g.Meta}
}

func readAllLimited(file multipart.File, max int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(file, max))
}

func randomID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
