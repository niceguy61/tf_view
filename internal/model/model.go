package model

type Module struct {
	ID            string `json:"id"`
	Path          string `json:"path"`
	DisplayName   string `json:"displayName"`
	ParentModule  string `json:"parentModule,omitempty"`
	ResourceCount int    `json:"resourceCount"`
}

type IconInfo struct {
	Path          string `json:"path"`
	Format        string `json:"format"`
	FallbackLevel string `json:"fallbackLevel"`
	ServiceKey    string `json:"serviceKey"`
}

type Node struct {
	ID                string   `json:"id"`
	Address           string   `json:"address"`
	Name              string   `json:"name"`
	ModulePath        string   `json:"modulePath"`
	ResourceType      string   `json:"resourceType"`
	Mode              string   `json:"mode"`
	AWSService        string   `json:"awsService"`
	PlacementScope    string   `json:"placementScope,omitempty"`
	PlacementClass    string   `json:"placementClass,omitempty"`
	AvailabilityZone  string   `json:"availabilityZone,omitempty"`
	AvailabilityZones []string `json:"availabilityZones,omitempty"`
	CIDRBlock         string   `json:"cidrBlock,omitempty"`
	SubnetCIDRs       []string `json:"subnetCidrs,omitempty"`
	SubnetID          string   `json:"subnetId,omitempty"`
	SubnetIDs         []string `json:"subnetIds,omitempty"`
	SubnetType        string   `json:"subnetType,omitempty"`
	DependsOn         []string `json:"dependsOn,omitempty"`
	InferredRefs      []string `json:"inferredRefs,omitempty"`
	Icon              IconInfo `json:"icon"`
	DiagnosticLabels  []string `json:"diagnosticLabels,omitempty"`
}

type Edge struct {
	Source     string  `json:"source"`
	Target     string  `json:"target"`
	Kind       string  `json:"kind"`
	Confidence float64 `json:"confidence"`
}

type ModuleEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Kind   string `json:"kind"`
}

type GraphMeta struct {
	SourceFile string   `json:"sourceFile"`
	Warnings   []string `json:"warnings"`
}

type Graph struct {
	Modules     []Module     `json:"modules"`
	Nodes       []Node       `json:"nodes"`
	Edges       []Edge       `json:"edges"`
	ModuleEdges []ModuleEdge `json:"moduleEdges,omitempty"`
	Meta        GraphMeta    `json:"meta"`
}
