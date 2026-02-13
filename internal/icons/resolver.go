package icons

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"tf_view/internal/model"
)

type mappingFile struct {
	TerraformResources []struct {
		ResourceType string `json:"resource_type"`
		IconPath     string `json:"icon_path"`
		Service      string `json:"service"`
	} `json:"terraform_resources"`
}

type Resolver struct {
	baseDir         string
	resourceToIcon  map[string]string
	resourceService map[string]string
	defaultIcon     string
}

func NewResolver(baseDir string) *Resolver {
	r := &Resolver{
		baseDir:         baseDir,
		resourceToIcon:  map[string]string{},
		resourceService: map[string]string{},
		defaultIcon:     "/icons/Architecture-Group-Icons_07312025/AWS-Cloud_32.svg",
	}
	r.loadMapping()
	return r
}

func (r *Resolver) loadMapping() {
	path := filepath.Join(r.baseDir, "mapping.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var m mappingFile
	if json.Unmarshal(b, &m) != nil {
		return
	}
	for _, item := range m.TerraformResources {
		t := strings.ToLower(strings.TrimSpace(item.ResourceType))
		if t == "" {
			continue
		}
		r.resourceToIcon[t] = "/icons/" + strings.TrimLeft(filepath.ToSlash(item.IconPath), "/")
		r.resourceService[t] = strings.ToLower(item.Service)
	}
}

func (r *Resolver) Resolve(resourceType string) model.IconInfo {
	rt := strings.ToLower(strings.TrimSpace(resourceType))
	if icon, ok := r.resourceToIcon[rt]; ok {
		format := "svg"
		if strings.HasSuffix(icon, ".png") {
			format = "png"
		}
		return model.IconInfo{Path: icon, Format: format, FallbackLevel: "resource", ServiceKey: r.resourceService[rt]}
	}
	service := strings.TrimPrefix(rt, "aws_")
	service = strings.Split(service, "_")[0]
	return model.IconInfo{Path: r.defaultIcon, Format: "svg", FallbackLevel: "generic", ServiceKey: service}
}
