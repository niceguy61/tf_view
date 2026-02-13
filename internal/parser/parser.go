package parser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"tf_view/internal/icons"
	"tf_view/internal/model"
)

type Parser struct {
	iconResolver *icons.Resolver
}

func New(iconResolver *icons.Resolver) *Parser {
	return &Parser{iconResolver: iconResolver}
}

func (p *Parser) ParseFile(path string) (model.Graph, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return model.Graph{}, err
	}
	return p.ParseBytes(b, path)
}

func (p *Parser) ParseBytes(b []byte, source string) (model.Graph, error) {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})

	var payload map[string]any
	if err := json.Unmarshal(b, &payload); err != nil {
		return model.Graph{}, err
	}

	graph := model.Graph{Meta: model.GraphMeta{SourceFile: source}}
	moduleMap := map[string]*model.Module{}
	nodeMap := map[string]*model.Node{}
	edges := map[string]model.Edge{}

	plannedRoot := getMap(payload, "planned_values", "root_module")
	if plannedRoot == nil {
		return graph, fmt.Errorf("planned_values.root_module not found")
	}

	var walkModule func(module map[string]any, currentPath string)
	walkModule = func(module map[string]any, currentPath string) {
		if currentPath == "" {
			currentPath = "root"
		}
		ensureModule(moduleMap, currentPath)

		resources := getSlice(module, "resources")
		for _, raw := range resources {
			res, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			addr := getString(res, "address")
			if addr == "" {
				continue
			}
			rType := getString(res, "type")
			name := getString(res, "name")
			mode := getString(res, "mode")
			modulePath := modulePathFromAddress(addr)
			if modulePath == "" {
				modulePath = currentPath
			}
			ensureModule(moduleMap, modulePath)
			moduleMap[modulePath].ResourceCount++

			dependsOnRaw := getStringSlice(res, "depends_on")
			dependsOn := make([]string, 0, len(dependsOnRaw))
			values, _ := res["values"].(map[string]any)
			az := getStringAny(values, "availability_zone")
			azs := uniqueStrings(getStringSliceAny(values, "availability_zones"))
			if az != "" {
				azs = uniqueStrings(append([]string{az}, azs...))
			}
			cidr := getStringAny(values, "cidr_block")
			subnetCIDRs := uniqueStrings(getStringSliceAny(values, "cidr_blocks"))
			if cidr != "" {
				subnetCIDRs = uniqueStrings(append([]string{cidr}, subnetCIDRs...))
			}
			subnetID := getStringAny(values, "subnet_id")
			subnetIDs := uniqueStrings(getStringSliceAny(values, "subnet_ids"))
			subnetIDs = uniqueStrings(append(subnetIDs, getStringSliceAny(values, "subnets")...))
			if subnetID != "" {
				subnetIDs = uniqueStrings(append([]string{subnetID}, subnetIDs...))
			}
			vpcID := getStringAny(values, "vpc_id")
			if subnetID == "" && len(subnetIDs) > 0 {
				subnetID = subnetIDs[0]
			}
			subnetType := ""
			if rType == "aws_subnet" {
				if subnetID == "" {
					subnetID = getStringAny(values, "id")
					if subnetID != "" {
						subnetIDs = uniqueStrings(append(subnetIDs, subnetID))
					}
				}
				if getBoolAny(values, "map_public_ip_on_launch") {
					subnetType = "public"
				} else {
					subnetType = "private"
				}
			}
			scope := classifyPlacementScope(rType, subnetID, vpcID)
			placementClass := classifyPlacementClass(scope, azs, subnetIDs)
			node := &model.Node{
				ID:                sanitizeID(addr),
				Address:           addr,
				Name:              name,
				ModulePath:        modulePath,
				ResourceType:      rType,
				Mode:              mode,
				AWSService:        guessService(rType),
				PlacementScope:    scope,
				PlacementClass:    placementClass,
				AvailabilityZone:  az,
				AvailabilityZones: azs,
				CIDRBlock:         cidr,
				SubnetCIDRs:       subnetCIDRs,
				SubnetID:          subnetID,
				SubnetIDs:         subnetIDs,
				SubnetType:        subnetType,
				DependsOn:         dependsOn,
				Icon:              p.iconResolver.Resolve(rType),
			}
			nodeMap[addr] = node

			for _, dep := range dependsOnRaw {
				target, ok := normalizeReferenceTarget(dep, modulePath)
				if !ok {
					continue
				}
				dependsOn = append(dependsOn, dep)
				edge := model.Edge{Source: sanitizeID(addr), Target: target, Kind: "depends_on", Confidence: 1.0}
				edges[edgeKey(edge)] = edge
			}
		}

		children := getSlice(module, "child_modules")
		for _, childRaw := range children {
			child, ok := childRaw.(map[string]any)
			if !ok {
				continue
			}
			childAddr := getString(child, "address")
			childPath := strings.TrimPrefix(childAddr, "module.")
			if childPath == "" {
				childPath = currentPath
			}
			ensureModule(moduleMap, childPath)
			moduleMap[childPath].ParentModule = parentModule(childPath)
			walkModule(child, childPath)
		}
	}

	walkModule(plannedRoot, "root")

	configRoot := getMap(payload, "configuration", "root_module")
	if configRoot != nil {
		walkConfig(configRoot, "root", edges, nodeMap)
		graph.ModuleEdges = collectModuleEdges(configRoot)
	}
	enrichPlacement(nodeMap)

	graph.Modules = modulesFromMap(moduleMap)
	graph.Nodes = nodesFromMap(nodeMap)
	graph.Edges = edgesFromMap(edges)
	graph.Meta.Warnings = append(graph.Meta.Warnings, validateEdges(graph.Nodes, graph.Edges)...)

	return graph, nil
}

func walkConfig(module map[string]any, currentPath string, edges map[string]model.Edge, nodeMap map[string]*model.Node) {
	resources := getSlice(module, "resources")
	for _, raw := range resources {
		res, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		addr := combineModule(currentPath, getString(res, "address"))
		expressions, _ := res["expressions"].(map[string]any)
		refs := collectRefs(expressions)
		if node, ok := nodeMap[addr]; ok {
			node.InferredRefs = uniqueStrings(append(node.InferredRefs, refs...))
		}
		for _, ref := range refs {
			target, ok := normalizeReferenceTarget(ref, currentPath)
			if !ok {
				continue
			}
			edge := model.Edge{Source: sanitizeID(addr), Target: target, Kind: "references", Confidence: 0.8}
			edges[edgeKey(edge)] = edge
		}
	}

	moduleCalls, _ := module["module_calls"].(map[string]any)
	for name, raw := range moduleCalls {
		call, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		child, _ := call["module"].(map[string]any)
		if child == nil {
			continue
		}
		path := name
		if currentPath != "root" {
			path = currentPath + "." + name
		}
		walkConfig(child, path, edges, nodeMap)
	}
}

func collectRefs(v any) []string {
	seen := map[string]struct{}{}
	var out []string
	var walk func(any)
	walk = func(x any) {
		switch val := x.(type) {
		case map[string]any:
			if refsRaw, ok := val["references"]; ok {
				if refs, ok := refsRaw.([]any); ok {
					for _, r := range refs {
						rs, ok := r.(string)
						if !ok || rs == "" {
							continue
						}
						if _, exists := seen[rs]; !exists {
							seen[rs] = struct{}{}
							out = append(out, rs)
						}
					}
				}
			}
			for _, vv := range val {
				walk(vv)
			}
		case []any:
			for _, vv := range val {
				walk(vv)
			}
		}
	}
	walk(v)
	return out
}

func validateEdges(nodes []model.Node, edges []model.Edge) []string {
	nodeset := map[string]struct{}{}
	for _, n := range nodes {
		nodeset[n.ID] = struct{}{}
	}
	var warns []string
	for _, e := range edges {
		if isDataTargetID(e.Target) {
			continue
		}
		if _, ok := nodeset[e.Target]; !ok {
			warns = append(warns, "unresolved target: "+e.Target)
		}
	}
	return warns
}

func ensureModule(mods map[string]*model.Module, path string) {
	if _, ok := mods[path]; ok {
		return
	}
	display := path
	if path == "root" {
		display = "root"
	} else {
		parts := strings.Split(path, ".")
		display = parts[len(parts)-1]
	}
	mods[path] = &model.Module{ID: sanitizeID(path), Path: path, DisplayName: display}
}

func modulesFromMap(m map[string]*model.Module) []model.Module {
	out := make([]model.Module, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func nodesFromMap(m map[string]*model.Node) []model.Node {
	out := make([]model.Node, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out
}

func edgesFromMap(m map[string]model.Edge) []model.Edge {
	out := make([]model.Edge, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source == out[j].Source {
			if out[i].Target == out[j].Target {
				return out[i].Kind < out[j].Kind
			}
			return out[i].Target < out[j].Target
		}
		return out[i].Source < out[j].Source
	})
	return out
}

func edgeKey(e model.Edge) string {
	return e.Source + "|" + e.Target + "|" + e.Kind
}

func getMap(m map[string]any, keys ...string) map[string]any {
	cur := any(m)
	for _, k := range keys {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = obj[k]
	}
	out, _ := cur.(map[string]any)
	return out
}

func getSlice(m map[string]any, key string) []any {
	v, ok := m[key].([]any)
	if !ok {
		return nil
	}
	return v
}

func getString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func getStringSlice(m map[string]any, key string) []string {
	arr, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		s, ok := v.(string)
		if ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func modulePathFromAddress(addr string) string {
	if !strings.HasPrefix(addr, "module.") {
		return "root"
	}
	parts := strings.Split(addr, ".")
	if len(parts) < 3 {
		return "root"
	}
	modParts := []string{}
	for i := 0; i < len(parts)-2; i += 2 {
		if parts[i] != "module" {
			break
		}
		modParts = append(modParts, parts[i+1])
	}
	if len(modParts) == 0 {
		return "root"
	}
	return strings.Join(modParts, ".")
}

func parentModule(path string) string {
	if path == "root" || path == "" {
		return ""
	}
	parts := strings.Split(path, ".")
	if len(parts) <= 1 {
		return "root"
	}
	return strings.Join(parts[:len(parts)-1], ".")
}

func sanitizeID(s string) string {
	r := strings.NewReplacer(".", "_", "[", "_", "]", "", "\"", "", "/", "_", "-", "_")
	return r.Replace(s)
}

func guessService(resourceType string) string {
	r := strings.TrimPrefix(strings.ToLower(resourceType), "aws_")
	parts := strings.Split(r, "_")
	if len(parts) == 0 {
		return "aws"
	}
	return parts[0]
}

func combineModule(modulePath, addr string) string {
	if modulePath == "" || modulePath == "root" || strings.HasPrefix(addr, "module.") {
		return addr
	}
	return "module." + modulePath + "." + addr
}

func normalizeReferenceTarget(ref, modulePath string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", false
	}

	// Ignore variable/local/meta references because they are not resource nodes.
	ignorePrefixes := []string{"var.", "local.", "each.", "path.", "terraform.", "count.", "self."}
	for _, p := range ignorePrefixes {
		if strings.HasPrefix(ref, p) {
			return "", false
		}
	}

	parts := strings.Split(ref, ".")
	if len(parts) < 2 {
		return "", false
	}

	// module.<name>.<resource-type>.<resource-name>[.attr...]
	if strings.HasPrefix(ref, "module.") {
		if len(parts) >= 4 && (strings.HasPrefix(parts[2], "aws_") || parts[2] == "data") {
			if parts[2] == "data" && len(parts) >= 5 {
				addr := strings.Join(parts[:5], ".")
				return sanitizeID(addr), true
			}
			addr := strings.Join(parts[:4], ".")
			return sanitizeID(addr), true
		}
		return "", false
	}

	// data.<resource-type>.<resource-name>[.attr...]
	if parts[0] == "data" {
		if len(parts) >= 3 {
			addr := strings.Join(parts[:3], ".")
			addr = combineModule(modulePath, addr)
			return sanitizeID(addr), true
		}
		return "", false
	}

	// <resource-type>.<resource-name>[.attr...]
	if strings.HasPrefix(parts[0], "aws_") {
		addr := strings.Join(parts[:2], ".")
		addr = combineModule(modulePath, addr)
		return sanitizeID(addr), true
	}

	return "", false
}

func isDataTargetID(id string) bool {
	return strings.HasPrefix(id, "data_aws_") || strings.Contains(id, "_data_aws_")
}

func collectModuleEdges(root map[string]any) []model.ModuleEdge {
	edgeSet := map[string]model.ModuleEdge{}

	var walk func(module map[string]any, currentPath string)
	walk = func(module map[string]any, currentPath string) {
		moduleCalls, _ := module["module_calls"].(map[string]any)
		for name, raw := range moduleCalls {
			call, ok := raw.(map[string]any)
			if !ok {
				continue
			}

			sourcePath := name
			if currentPath != "root" {
				sourcePath = currentPath + "." + name
			}

			expressions, _ := call["expressions"].(map[string]any)
			refs := collectRefs(expressions)
			for _, ref := range refs {
				targetPath, ok := modulePathFromModuleReference(ref)
				if !ok || targetPath == "" || targetPath == sourcePath {
					continue
				}
				k := sourcePath + "|" + targetPath
				edgeSet[k] = model.ModuleEdge{
					Source: sourcePath,
					Target: targetPath,
					Kind:   "module_reference",
				}
			}

			child, _ := call["module"].(map[string]any)
			if child != nil {
				walk(child, sourcePath)
			}
		}
	}

	walk(root, "root")

	out := make([]model.ModuleEdge, 0, len(edgeSet))
	for _, e := range edgeSet {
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

func modulePathFromModuleReference(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if !strings.HasPrefix(ref, "module.") {
		return "", false
	}

	parts := strings.Split(ref, ".")
	if len(parts) < 2 {
		return "", false
	}

	mods := []string{}
	i := 0
	for i < len(parts)-1 {
		if parts[i] != "module" {
			break
		}
		mods = append(mods, parts[i+1])
		i += 2
	}
	if len(mods) == 0 {
		return "", false
	}
	return strings.Join(mods, "."), true
}

func getStringAny(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func getBoolAny(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, ok := m[key].(bool)
	if !ok {
		return false
	}
	return b
}

func getStringSliceAny(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

type subnetPlacement struct {
	az         string
	subnetType string
	cidr       string
}

func enrichPlacement(nodeMap map[string]*model.Node) {
	subnetByID := map[string]subnetPlacement{}
	nodeByID := map[string]*model.Node{}
	moduleLBClass := map[string]string{}
	for _, n := range nodeMap {
		nodeByID[n.ID] = n
		if n.ResourceType == "aws_lb" {
			cl := placementClassForPropagation(n)
			if cl == "multi-az" || moduleLBClass[n.ModulePath] == "" {
				moduleLBClass[n.ModulePath] = cl
			}
		}
		if n.ResourceType == "aws_subnet" && n.SubnetID != "" {
			subnetByID[n.SubnetID] = subnetPlacement{
				az:         n.AvailabilityZone,
				subnetType: n.SubnetType,
				cidr:       n.CIDRBlock,
			}
			subnetByID[n.Address] = subnetByID[n.SubnetID]
		}
		if n.ResourceType == "aws_subnet" {
			subnetByID[n.Address] = subnetPlacement{
				az:         n.AvailabilityZone,
				subnetType: n.SubnetType,
				cidr:       n.CIDRBlock,
			}
		}
	}

	for _, n := range nodeMap {
		hasSubnetSetRef := false
		if len(n.InferredRefs) > 0 {
			if n.SubnetType == "" {
				if inferredType := inferSubnetTypeFromRefs(n.InferredRefs); inferredType != "" {
					n.SubnetType = inferredType
				}
			}
			for _, ref := range n.InferredRefs {
				if strings.HasPrefix(ref, "data.aws_subnets.") {
					hasSubnetSetRef = true
				}
				targetID, ok := normalizeReferenceTarget(ref, n.ModulePath)
				if !ok {
					continue
				}
				target, ok := nodeByID[targetID]
				if !ok || target.ResourceType != "aws_subnet" {
					continue
				}
				if target.SubnetID != "" {
					n.SubnetIDs = uniqueStrings(append(n.SubnetIDs, target.SubnetID))
				}
				n.SubnetIDs = uniqueStrings(append(n.SubnetIDs, target.Address))
				n.AvailabilityZones = uniqueStrings(append(n.AvailabilityZones, target.AvailabilityZone))
				n.AvailabilityZones = uniqueStrings(append(n.AvailabilityZones, target.AvailabilityZones...))
				if target.CIDRBlock != "" {
					n.SubnetCIDRs = uniqueStrings(append(n.SubnetCIDRs, target.CIDRBlock))
				}
				n.SubnetCIDRs = uniqueStrings(append(n.SubnetCIDRs, target.SubnetCIDRs...))
				if n.SubnetType == "" && target.SubnetType != "" {
					n.SubnetType = target.SubnetType
				} else if n.SubnetType != "" && target.SubnetType != "" && n.SubnetType != target.SubnetType {
					n.SubnetType = "mixed"
				}
			}
			if n.SubnetID == "" && len(n.SubnetIDs) > 0 {
				n.SubnetID = n.SubnetIDs[0]
			}
			if n.AvailabilityZone == "" && len(n.AvailabilityZones) > 0 {
				n.AvailabilityZone = n.AvailabilityZones[0]
			}
		}

		if n.SubnetID != "" || len(n.SubnetIDs) > 0 {
			azs := append([]string{}, n.AvailabilityZones...)
			subnetTypes := map[string]struct{}{}
			for _, sid := range n.SubnetIDs {
				if meta, ok := subnetByID[sid]; ok {
					if meta.az != "" {
						azs = append(azs, meta.az)
					}
					if meta.subnetType != "" {
						subnetTypes[meta.subnetType] = struct{}{}
					}
					if meta.cidr != "" {
						n.SubnetCIDRs = uniqueStrings(append(n.SubnetCIDRs, meta.cidr))
					}
				}
			}
			n.AvailabilityZones = uniqueStrings(azs)
			if n.AvailabilityZone == "" && len(n.AvailabilityZones) > 0 {
				n.AvailabilityZone = n.AvailabilityZones[0]
			}
			if n.SubnetType == "" {
				if len(subnetTypes) == 1 {
					for t := range subnetTypes {
						n.SubnetType = t
					}
				} else if len(subnetTypes) > 1 {
					n.SubnetType = "mixed"
				}
			}
		}
		if len(n.SubnetIDs) > 0 || len(n.AvailabilityZones) > 0 {
			n.PlacementScope = "vpc"
		}
		if isTargetGroupResource(n.ResourceType) && moduleLBClass[n.ModulePath] == "multi-az" {
			n.PlacementClass = "multi-az"
		}
		if hasSubnetSetRef && n.PlacementScope == "vpc" {
			// Expression like data.aws_subnets.*.ids implies subnet-set attachment.
			if n.PlacementClass != "multi-az" {
				n.PlacementClass = "multi-az"
			}
		}

		if isLoadBalancerChildResource(n.ResourceType) || isTargetGroupResource(n.ResourceType) {
			lb := findLinkedLoadBalancerNode(n, nodeByID)
			if lb == nil && isTargetGroupResource(n.ResourceType) {
				lb = findLinkedLoadBalancerForTargetGroup(n, nodeByID)
			}
			if lb != nil {
				n.PlacementScope = "vpc"
				n.PlacementClass = placementClassForPropagation(lb)
				n.AvailabilityZones = uniqueStrings(append(n.AvailabilityZones, lb.AvailabilityZones...))
				n.SubnetIDs = uniqueStrings(append(n.SubnetIDs, lb.SubnetIDs...))
				n.SubnetCIDRs = uniqueStrings(append(n.SubnetCIDRs, lb.SubnetCIDRs...))
				if n.SubnetType == "" {
					n.SubnetType = lb.SubnetType
				}
				if n.PlacementClass == "multi-az" {
					n.AvailabilityZone = ""
				} else if n.AvailabilityZone == "" && len(n.AvailabilityZones) > 0 {
					n.AvailabilityZone = n.AvailabilityZones[0]
				}
			}
		}
	}

	moduleAZCount := map[string]map[string]int{}
	for _, n := range nodeMap {
		if n.ModulePath == "" || n.AvailabilityZone == "" {
			continue
		}
		if _, ok := moduleAZCount[n.ModulePath]; !ok {
			moduleAZCount[n.ModulePath] = map[string]int{}
		}
		moduleAZCount[n.ModulePath][n.AvailabilityZone]++
	}

	moduleDefaultAZ := map[string]string{}
	for modulePath, counts := range moduleAZCount {
		bestAZ := ""
		bestCount := -1
		for az, c := range counts {
			if c > bestCount {
				bestCount = c
				bestAZ = az
			}
		}
		if bestAZ != "" {
			moduleDefaultAZ[modulePath] = bestAZ
		}
	}

	for _, n := range nodeMap {
		if n.AvailabilityZone != "" {
			continue
		}
		if n.PlacementClass == "multi-az" {
			continue
		}
		if n.PlacementScope == "vpc" && n.SubnetID == "" && len(n.SubnetIDs) == 0 {
			// Keep VPC-wide resources (no subnet/AZ binding) out of single-AZ fallback.
			continue
		}
		if az, ok := moduleDefaultAZ[n.ModulePath]; ok {
			n.AvailabilityZone = az
			if len(n.AvailabilityZones) == 0 {
				n.AvailabilityZones = []string{az}
			}
		}
	}

	for _, n := range nodeMap {
		if n.PlacementScope == "" {
			n.PlacementScope = "region"
		}
		if shouldTreatAsVpcWideResource(n) {
			n.PlacementClass = "multi-az"
			n.AvailabilityZone = ""
			continue
		}
		if isTargetGroupResource(n.ResourceType) && shouldTreatTargetGroupAsMultiAZ(n, nodeByID) {
			n.PlacementScope = "vpc"
			n.PlacementClass = "multi-az"
			n.AvailabilityZone = ""
			continue
		}
		if isLoadBalancerChildResource(n.ResourceType) || isTargetGroupResource(n.ResourceType) {
			lb := findLinkedLoadBalancerNode(n, nodeByID)
			if lb == nil && isTargetGroupResource(n.ResourceType) {
				lb = findLinkedLoadBalancerForTargetGroup(n, nodeByID)
			}
			if lb != nil {
				n.PlacementScope = "vpc"
				n.PlacementClass = placementClassForPropagation(lb)
				n.AvailabilityZones = uniqueStrings(append(n.AvailabilityZones, lb.AvailabilityZones...))
				n.SubnetIDs = uniqueStrings(append(n.SubnetIDs, lb.SubnetIDs...))
				n.SubnetCIDRs = uniqueStrings(append(n.SubnetCIDRs, lb.SubnetCIDRs...))
				if n.SubnetType == "" {
					n.SubnetType = lb.SubnetType
				}
				if n.PlacementClass == "multi-az" {
					n.AvailabilityZone = ""
				}
				if n.PlacementClass == "multi-az" {
					continue
				}
			}
		}
		if n.PlacementScope == "vpc" && hasSubnetSetReference(n.InferredRefs) {
			n.PlacementClass = "multi-az"
			continue
		}
		computedClass := classifyPlacementClass(n.PlacementScope, n.AvailabilityZones, n.SubnetIDs)
		if n.PlacementClass == "multi-az" {
			continue
		}
		n.PlacementClass = computedClass
	}
}

func classifyPlacementScope(resourceType, subnetID, vpcID string) string {
	if subnetID != "" || vpcID != "" {
		return "vpc"
	}

	rt := strings.ToLower(resourceType)
	vpcPrefixes := []string{
		"aws_vpc",
		"aws_subnet",
		"aws_route_",
		"aws_network_acl",
		"aws_security_group",
		"aws_internet_gateway",
		"aws_nat_gateway",
		"aws_vpc_endpoint",
		"aws_lb",
		"aws_lb_listener",
		"aws_lb_target_group",
		"aws_ec2_",
	}
	for _, p := range vpcPrefixes {
		if strings.HasPrefix(rt, p) {
			return "vpc"
		}
	}

	regionPrefixes := []string{
		"aws_iam_",
		"aws_s3_",
		"aws_dynamodb_",
		"aws_cloudfront_",
		"aws_route53_",
		"aws_acm_",
		"aws_ecr_",
		"aws_ecs_cluster",
		"aws_ecs_task_definition",
		"aws_kms_",
	}
	for _, p := range regionPrefixes {
		if strings.HasPrefix(rt, p) {
			return "region"
		}
	}

	return "region"
}

func classifyPlacementClass(scope string, azs, subnetIDs []string) string {
	if scope != "vpc" {
		return "regional"
	}
	if len(uniqueStrings(azs)) > 1 || len(uniqueStrings(subnetIDs)) > 1 {
		return "multi-az"
	}
	return "single-az"
}

func hasSubnetSetReference(refs []string) bool {
	for _, ref := range refs {
		if strings.HasPrefix(strings.TrimSpace(ref), "data.aws_subnets.") {
			return true
		}
	}
	return false
}

func isLoadBalancerChildResource(resourceType string) bool {
	switch resourceType {
	case "aws_lb_listener", "aws_lb_listener_rule":
		return true
	default:
		return false
	}
}

func isTargetGroupResource(resourceType string) bool {
	return resourceType == "aws_lb_target_group"
}

func findLinkedLoadBalancerNode(n *model.Node, nodeByID map[string]*model.Node) *model.Node {
	refs := make([]string, 0, len(n.InferredRefs)+len(n.DependsOn))
	refs = append(refs, n.InferredRefs...)
	refs = append(refs, n.DependsOn...)
	for _, ref := range refs {
		targetID, ok := normalizeReferenceTarget(ref, n.ModulePath)
		if !ok {
			continue
		}
		target, ok := nodeByID[targetID]
		if !ok {
			continue
		}
		if target.ResourceType == "aws_lb" {
			return target
		}
	}
	return nil
}

func findLinkedLoadBalancerForTargetGroup(tg *model.Node, nodeByID map[string]*model.Node) *model.Node {
	for _, candidate := range nodeByID {
		if !isLoadBalancerChildResource(candidate.ResourceType) {
			continue
		}
		refs := append(append([]string{}, candidate.InferredRefs...), candidate.DependsOn...)
		usesTargetGroup := false
		tgPrefix := "aws_lb_target_group." + tg.Name + "."
		for _, ref := range refs {
			trimmed := strings.TrimSpace(ref)
			if strings.HasPrefix(trimmed, tgPrefix) {
				usesTargetGroup = true
				break
			}
			targetID, ok := normalizeReferenceTarget(ref, candidate.ModulePath)
			if !ok {
				continue
			}
			if targetID == tg.ID {
				usesTargetGroup = true
				break
			}
		}
		if !usesTargetGroup {
			continue
		}
		for _, ref := range refs {
			trimmed := strings.TrimSpace(ref)
			if !strings.HasPrefix(trimmed, "aws_lb.") && !strings.Contains(trimmed, ".aws_lb.") {
				continue
			}
			targetID, ok := normalizeReferenceTarget(ref, candidate.ModulePath)
			if !ok {
				continue
			}
			if lb, ok := nodeByID[targetID]; ok && lb.ResourceType == "aws_lb" {
				return lb
			}
		}
	}
	return nil
}

func placementClassForPropagation(lb *model.Node) string {
	if lb == nil {
		return "single-az"
	}
	if hasSubnetSetReference(lb.InferredRefs) {
		return "multi-az"
	}
	if lb.PlacementClass == "multi-az" {
		return "multi-az"
	}
	return classifyPlacementClass("vpc", lb.AvailabilityZones, lb.SubnetIDs)
}

func shouldTreatTargetGroupAsMultiAZ(tg *model.Node, nodeByID map[string]*model.Node) bool {
	for _, n := range nodeByID {
		if n.ResourceType != "aws_lb" {
			continue
		}
		if n.ModulePath != tg.ModulePath {
			continue
		}
		if placementClassForPropagation(n) == "multi-az" {
			return true
		}
	}
	if lb := findLinkedLoadBalancerForTargetGroup(tg, nodeByID); lb != nil {
		return placementClassForPropagation(lb) == "multi-az"
	}
	return false
}

func shouldTreatAsVpcWideResource(n *model.Node) bool {
	if n == nil {
		return false
	}
	if n.PlacementScope != "vpc" {
		return false
	}
	if n.ResourceType == "aws_subnet" {
		return false
	}
	if n.SubnetID != "" || len(n.SubnetIDs) > 0 {
		return false
	}
	if n.AvailabilityZone != "" || len(n.AvailabilityZones) > 0 {
		return false
	}
	return true
}

func inferSubnetTypeFromRefs(refs []string) string {
	for _, ref := range refs {
		r := strings.ToLower(strings.TrimSpace(ref))
		if strings.Contains(r, "public") {
			return "public"
		}
		if strings.Contains(r, "private") {
			return "private"
		}
	}
	return ""
}
