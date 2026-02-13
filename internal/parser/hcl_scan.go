package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tf_view/internal/model"
)

type hclBlock struct {
	first  string
	second string
	body   string
}

type subnetCatalogEntry struct {
	ID         string
	CIDR       string
	AZ         string
	SubnetType string
}

var (
	resourceHeaderRe = regexp.MustCompile(`(?m)\bresource\s+"([^"]+)"\s+"([^"]+)"\s*\{`)
	moduleHeaderRe   = regexp.MustCompile(`(?m)\bmodule\s+"([^"]+)"\s*\{`)
	sourceAttrRe     = regexp.MustCompile(`(?m)\bsource\s*=\s*"([^"]+)"`)
	azAttrRe         = regexp.MustCompile(`(?m)\bavailability_zone\s*=\s*"([^"]+)"`)
	azsAttrRe        = regexp.MustCompile(`(?ms)\bavailability_zones\s*=\s*\[([^\]]*)\]`)
	cidrAttrRe       = regexp.MustCompile(`(?m)\bcidr_block\s*=\s*"([^"]+)"`)
	cidrsAttrRe      = regexp.MustCompile(`(?ms)\bcidr_blocks\s*=\s*\[([^\]]*)\]`)
	subnetIDAttrRe   = regexp.MustCompile(`(?m)\bsubnet_id\s*=\s*"([^"]+)"`)
	vpcIDAttrRe      = regexp.MustCompile(`(?m)\bvpc_id\s*=\s*"([^"]+)"`)
	subnetIDsAttrRe  = regexp.MustCompile(`(?ms)\bsubnet_ids\s*=\s*\[([^\]]*)\]`)
	subnetsAttrRe    = regexp.MustCompile(`(?ms)\bsubnets\s*=\s*\[([^\]]*)\]`)
	dependsOnRe      = regexp.MustCompile(`(?ms)\bdepends_on\s*=\s*\[([^\]]*)\]`)
	quotedStringRe   = regexp.MustCompile(`"([^"]+)"`)
	tfRefRe          = regexp.MustCompile(`(?:module\.[A-Za-z0-9_]+\.[A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)*)|(?:(?:data\.)?aws_[A-Za-z0-9_]+\.[A-Za-z0-9_]+(?:\[[^\]]+\])?(?:\.[A-Za-z0-9_]+)*)`)
)

func (p *Parser) ParseTerraformDir(rootDir string) (model.Graph, error) {
	rootAbs, err := filepath.Abs(rootDir)
	if err != nil {
		return model.Graph{}, err
	}
	info, err := os.Stat(rootAbs)
	if err != nil {
		return model.Graph{}, err
	}
	if !info.IsDir() {
		return model.Graph{}, fmt.Errorf("scan root is not a directory: %s", rootAbs)
	}

	graph := model.Graph{Meta: model.GraphMeta{SourceFile: "scan:" + rootAbs}}
	moduleMap := map[string]*model.Module{}
	nodeMap := map[string]*model.Node{}
	edges := map[string]model.Edge{}
	moduleEdges := map[string]model.ModuleEdge{}
	scanned := map[string]struct{}{}
	seenWarn := map[string]struct{}{}

	addWarn := func(msg string) {
		if msg == "" {
			return
		}
		if _, ok := seenWarn[msg]; ok {
			return
		}
		seenWarn[msg] = struct{}{}
		graph.Meta.Warnings = append(graph.Meta.Warnings, msg)
	}

	ensureModule(moduleMap, "root")
	if err := p.scanModuleDir(rootAbs, "root", moduleMap, nodeMap, edges, moduleEdges, scanned, addWarn); err != nil {
		return model.Graph{}, err
	}
	if catalog, err := loadSubnetCatalog(rootAbs); err == nil && len(catalog) > 0 {
		applySubnetCatalog(nodeMap, moduleMap, catalog)
	}

	enrichPlacement(nodeMap)
	graph.Modules = modulesFromMap(moduleMap)
	graph.Nodes = nodesFromMap(nodeMap)
	graph.Edges = edgesFromMap(edges)
	graph.ModuleEdges = moduleEdgesFromMap(moduleEdges)
	graph.Meta.Warnings = append(graph.Meta.Warnings, validateEdges(graph.Nodes, graph.Edges)...)
	return graph, nil
}

func (p *Parser) scanModuleDir(
	dir string,
	modulePath string,
	moduleMap map[string]*model.Module,
	nodeMap map[string]*model.Node,
	edges map[string]model.Edge,
	moduleEdges map[string]model.ModuleEdge,
	scanned map[string]struct{},
	addWarn func(string),
) error {
	key := modulePath + "|" + dir
	if _, ok := scanned[key]; ok {
		return nil
	}
	scanned[key] = struct{}{}

	files, err := filepath.Glob(filepath.Join(dir, "*.tf"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	if len(files) == 0 {
		addWarn(fmt.Sprintf("no tf files in module path %s (%s)", modulePath, dir))
		return nil
	}

	ensureModule(moduleMap, modulePath)
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			addWarn(fmt.Sprintf("failed to read %s: %v", file, err))
			continue
		}
		src := string(b)

		resBlocks := extractBlocks(src, resourceHeaderRe)
		for _, rb := range resBlocks {
			addr := buildResourceAddress(modulePath, rb.first, rb.second)
			scope := "region"
			az := firstMatch(azAttrRe, rb.body)
			azs := firstListString(azsAttrRe, rb.body)
			if az != "" {
				azs = uniqueStrings(append([]string{az}, azs...))
			}
			cidr := firstMatch(cidrAttrRe, rb.body)
			subnetCIDRs := firstListString(cidrsAttrRe, rb.body)
			if cidr != "" {
				subnetCIDRs = uniqueStrings(append([]string{cidr}, subnetCIDRs...))
			}
			subnetID := firstMatch(subnetIDAttrRe, rb.body)
			subnetIDs := firstListString(subnetIDsAttrRe, rb.body)
			subnetIDs = uniqueStrings(append(subnetIDs, firstListString(subnetsAttrRe, rb.body)...))
			if subnetID != "" {
				subnetIDs = uniqueStrings(append([]string{subnetID}, subnetIDs...))
			}
			vpcID := firstMatch(vpcIDAttrRe, rb.body)
			if subnetID == "" && len(subnetIDs) > 0 {
				subnetID = subnetIDs[0]
			}
			subnetType := ""
			if rb.first == "aws_subnet" {
				if strings.Contains(rb.body, "map_public_ip_on_launch = true") {
					subnetType = "public"
				} else {
					subnetType = "private"
				}
			}
			scope = classifyPlacementScope(rb.first, subnetID, vpcID)
			placementClass := classifyPlacementClass(scope, azs, subnetIDs)

			n := &model.Node{
				ID:                sanitizeID(addr),
				Address:           addr,
				Name:              rb.second,
				ModulePath:        modulePath,
				ResourceType:      rb.first,
				Mode:              "managed",
				AWSService:        guessService(rb.first),
				PlacementScope:    scope,
				PlacementClass:    placementClass,
				AvailabilityZone:  az,
				AvailabilityZones: azs,
				CIDRBlock:         cidr,
				SubnetCIDRs:       subnetCIDRs,
				SubnetID:          subnetID,
				SubnetIDs:         subnetIDs,
				SubnetType:        subnetType,
				Icon:              p.iconResolver.Resolve(rb.first),
			}
			ensureModule(moduleMap, modulePath)
			moduleMap[modulePath].ResourceCount++
			nodeMap[addr] = n

			depRefs := extractDependsOnRefs(rb.body)
			for _, dep := range depRefs {
				target, ok := normalizeReferenceTarget(dep, modulePath)
				if !ok {
					continue
				}
				n.DependsOn = append(n.DependsOn, dep)
				e := model.Edge{Source: n.ID, Target: target, Kind: "depends_on", Confidence: 0.95}
				edges[edgeKey(e)] = e
			}

			refSet := map[string]struct{}{}
			for _, dep := range depRefs {
				refSet[dep] = struct{}{}
			}
			for _, ref := range extractReferences(rb.body) {
				if _, isDep := refSet[ref]; isDep {
					continue
				}
				target, ok := normalizeReferenceTarget(ref, modulePath)
				if !ok {
					n.InferredRefs = append(n.InferredRefs, ref)
					continue
				}
				n.InferredRefs = append(n.InferredRefs, ref)
				e := model.Edge{Source: n.ID, Target: target, Kind: "references", Confidence: 0.6}
				edges[edgeKey(e)] = e
			}
		}

		modBlocks := extractBlocks(src, moduleHeaderRe)
		for _, mb := range modBlocks {
			childPath := mb.first
			if modulePath != "root" {
				childPath = modulePath + "." + childPath
			}
			ensureModule(moduleMap, childPath)
			moduleMap[childPath].ParentModule = parentModule(childPath)

			for _, ref := range extractReferences(mb.body) {
				targetPath, ok := modulePathFromModuleReference(ref)
				if !ok || targetPath == "" || targetPath == childPath {
					continue
				}
				k := childPath + "|" + targetPath
				moduleEdges[k] = model.ModuleEdge{Source: childPath, Target: targetPath, Kind: "module_reference"}
			}

			srcPath := firstMatch(sourceAttrRe, mb.body)
			if srcPath == "" {
				addWarn(fmt.Sprintf("module %s has no source attribute", childPath))
				continue
			}
			if !isLocalModuleSource(srcPath) {
				addWarn(fmt.Sprintf("module %s source not local: %s", childPath, srcPath))
				continue
			}
			absModuleDir := filepath.Clean(filepath.Join(dir, srcPath))
			if st, err := os.Stat(absModuleDir); err != nil || !st.IsDir() {
				addWarn(fmt.Sprintf("module source not found: %s (%s)", childPath, absModuleDir))
				continue
			}
			if err := p.scanModuleDir(absModuleDir, childPath, moduleMap, nodeMap, edges, moduleEdges, scanned, addWarn); err != nil {
				addWarn(fmt.Sprintf("failed scanning module source %s: %v", childPath, err))
			}
		}
	}

	return nil
}

func moduleEdgesFromMap(m map[string]model.ModuleEdge) []model.ModuleEdge {
	out := make([]model.ModuleEdge, 0, len(m))
	for _, e := range m {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source == out[j].Source {
			return out[i].Target < out[j].Target
		}
		return out[i].Source < out[j].Source
	})
	return out
}

func buildResourceAddress(modulePath, rType, name string) string {
	base := rType + "." + name
	if modulePath == "" || modulePath == "root" {
		return base
	}
	return "module." + modulePath + "." + base
}

func extractBlocks(src string, headerRe *regexp.Regexp) []hclBlock {
	matches := headerRe.FindAllStringSubmatchIndex(src, -1)
	out := make([]hclBlock, 0, len(matches))
	for _, m := range matches {
		fullStart, fullEnd := m[0], m[1]
		header := src[fullStart:fullEnd]
		openRel := strings.LastIndex(header, "{")
		if openRel < 0 {
			continue
		}
		open := fullStart + openRel
		closeIdx, ok := findMatchingBrace(src, open)
		if !ok || closeIdx <= open {
			continue
		}
		first := src[m[2]:m[3]]
		second := ""
		if len(m) >= 6 && m[4] >= 0 && m[5] >= 0 {
			second = src[m[4]:m[5]]
		}
		out = append(out, hclBlock{
			first:  strings.TrimSpace(first),
			second: strings.TrimSpace(second),
			body:   src[open+1 : closeIdx],
		})
	}
	return out
}

func findMatchingBrace(src string, open int) (int, bool) {
	if open < 0 || open >= len(src) || src[open] != '{' {
		return -1, false
	}
	depth := 0
	inStr := false
	inLineComment := false
	inBlockComment := false
	escape := false

	for i := open; i < len(src); i++ {
		ch := src[i]
		next := byte(0)
		if i+1 < len(src) {
			next = src[i+1]
		}

		if inLineComment {
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			if ch == '*' && next == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if inStr {
			if escape {
				escape = false
				continue
			}
			if ch == '\\' {
				escape = true
				continue
			}
			if ch == '"' {
				inStr = false
			}
			continue
		}

		if ch == '/' && next == '/' {
			inLineComment = true
			i++
			continue
		}
		if ch == '/' && next == '*' {
			inBlockComment = true
			i++
			continue
		}
		if ch == '"' {
			inStr = true
			continue
		}
		if ch == '{' {
			depth++
			continue
		}
		if ch == '}' {
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return -1, false
}

func firstMatch(re *regexp.Regexp, src string) string {
	m := re.FindStringSubmatch(src)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func firstListString(re *regexp.Regexp, src string) []string {
	m := re.FindStringSubmatch(src)
	if len(m) < 2 {
		return nil
	}
	items := quotedStringRe.FindAllStringSubmatch(m[1], -1)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if len(item) < 2 {
			continue
		}
		v := strings.TrimSpace(item[1])
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func extractDependsOnRefs(body string) []string {
	m := dependsOnRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return nil
	}
	return uniqueStrings(tfRefRe.FindAllString(m[1], -1))
}

func extractReferences(body string) []string {
	return uniqueStrings(tfRefRe.FindAllString(body, -1))
}

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func loadSubnetCatalog(rootDir string) ([]subnetCatalogEntry, error) {
	files, err := filepath.Glob(filepath.Join(rootDir, "environments", "*.y*ml"))
	if err != nil || len(files) == 0 {
		return nil, err
	}
	sort.Strings(files)
	var out []subnetCatalogEntry
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		out = append(out, parseSubnetCatalogYAML(string(b))...)
	}
	return out, nil
}

func parseSubnetCatalogYAML(src string) []subnetCatalogEntry {
	lines := strings.Split(src, "\n")
	section := ""
	cur := subnetCatalogEntry{}
	flush := func(out *[]subnetCatalogEntry) {
		if cur.ID == "" {
			return
		}
		*out = append(*out, cur)
		cur = subnetCatalogEntry{}
	}
	var out []subnetCatalogEntry

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "public_subnets:"):
			flush(&out)
			section = "public"
			continue
		case strings.HasPrefix(line, "private_subnets:"):
			flush(&out)
			section = "private"
			continue
		case strings.HasSuffix(line, ":") && !strings.HasPrefix(line, "- "):
			flush(&out)
			section = ""
			continue
		}
		if section == "" {
			continue
		}
		if strings.HasPrefix(line, "- id:") {
			flush(&out)
			cur = subnetCatalogEntry{
				ID:         trimYAMLValue(strings.TrimSpace(strings.TrimPrefix(line, "- id:"))),
				SubnetType: section,
			}
			continue
		}
		if cur.ID == "" {
			continue
		}
		if strings.HasPrefix(line, "cidr:") {
			cur.CIDR = trimYAMLValue(strings.TrimSpace(strings.TrimPrefix(line, "cidr:")))
			continue
		}
		if strings.HasPrefix(line, "az:") {
			cur.AZ = trimYAMLValue(strings.TrimSpace(strings.TrimPrefix(line, "az:")))
			continue
		}
	}
	flush(&out)
	return out
}

func trimYAMLValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.Trim(v, `"`)
	v = strings.Trim(v, `'`)
	return strings.TrimSpace(v)
}

func applySubnetCatalog(nodeMap map[string]*model.Node, moduleMap map[string]*model.Module, catalog []subnetCatalogEntry) {
	if len(catalog) == 0 {
		return
	}
	byType := map[string][]subnetCatalogEntry{}
	existsBySubnetID := map[string]struct{}{}
	for _, n := range nodeMap {
		if n.ResourceType == "aws_subnet" {
			if n.SubnetID != "" {
				existsBySubnetID[n.SubnetID] = struct{}{}
			}
			if n.CIDRBlock == "" && len(n.SubnetCIDRs) > 0 {
				n.CIDRBlock = n.SubnetCIDRs[0]
			}
		}
	}
	for _, e := range catalog {
		if e.ID == "" {
			continue
		}
		byType[e.SubnetType] = append(byType[e.SubnetType], e)
		if _, ok := existsBySubnetID[e.ID]; ok {
			continue
		}
		modulePath := "networking"
		ensureModule(moduleMap, modulePath)
		addr := buildResourceAddress(modulePath, "aws_subnet", "catalog_"+sanitizeID(e.ID))
		nodeMap[addr] = &model.Node{
			ID:                sanitizeID(addr),
			Address:           addr,
			Name:              e.ID,
			ModulePath:        modulePath,
			ResourceType:      "aws_subnet",
			Mode:              "data",
			AWSService:        guessService("aws_subnet"),
			PlacementScope:    "vpc",
			PlacementClass:    "single-az",
			AvailabilityZone:  e.AZ,
			AvailabilityZones: uniqueStrings([]string{e.AZ}),
			CIDRBlock:         e.CIDR,
			SubnetCIDRs:       uniqueStrings([]string{e.CIDR}),
			SubnetID:          e.ID,
			SubnetIDs:         uniqueStrings([]string{e.ID}),
			SubnetType:        e.SubnetType,
		}
		moduleMap[modulePath].ResourceCount++
	}

	for _, n := range nodeMap {
		if n.PlacementScope != "vpc" {
			continue
		}
		refType := inferSubnetTypeFromRefs(n.InferredRefs)
		if refType == "" {
			continue
		}
		if n.SubnetType == "" {
			n.SubnetType = refType
		}
		entries := byType[refType]
		if len(entries) == 0 {
			continue
		}
		for _, e := range entries {
			if e.ID != "" {
				n.SubnetIDs = uniqueStrings(append(n.SubnetIDs, e.ID))
			}
			if e.CIDR != "" {
				n.SubnetCIDRs = uniqueStrings(append(n.SubnetCIDRs, e.CIDR))
				if n.CIDRBlock == "" {
					n.CIDRBlock = e.CIDR
				}
			}
			if e.AZ != "" {
				n.AvailabilityZones = uniqueStrings(append(n.AvailabilityZones, e.AZ))
				if n.AvailabilityZone == "" {
					n.AvailabilityZone = e.AZ
				}
			}
		}
	}
}

func isLocalModuleSource(source string) bool {
	if strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../") {
		return true
	}
	if strings.HasPrefix(source, "/") {
		return true
	}
	return false
}
