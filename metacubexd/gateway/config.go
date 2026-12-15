package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed content/starter.yaml
var starterProfile []byte

type tunExclusions struct {
	Routes     []string `yaml:"route-exclude-address"`
	LegacyIPv4 []string `yaml:"inet4-route-exclude-address"`
	LegacyIPv6 []string `yaml:"inet6-route-exclude-address"`
}

func protectConfig(input []byte) ([]byte, error) {
	var starter struct {
		TUN tunExclusions `yaml:"tun"`
	}
	if err := yaml.Unmarshal(starterProfile, &starter); err != nil {
		return nil, fmt.Errorf("load packaged TUN exclusions: %w", err)
	}
	if len(starter.TUN.Routes) == 0 {
		return nil, errors.New("missing packaged TUN exclusions")
	}

	var document yaml.Node
	if err := yaml.Unmarshal(input, &document); err != nil {
		return nil, fmt.Errorf("parse Mihomo configuration: %w", err)
	}
	root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if len(document.Content) > 0 && document.Content[0].Tag != "!!null" {
		root = document.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("Mihomo configuration must be a YAML mapping")
	}

	// Decode the effective sections so YAML aliases and inherited keys are
	// accounted for before adding an explicit exclusion list.
	var sections struct {
		TUN       yaml.Node `yaml:"tun"`
		Listeners yaml.Node `yaml:"listeners"`
	}
	if err := root.Decode(&sections); err != nil {
		return nil, fmt.Errorf("read Mihomo TUN configuration: %w", err)
	}

	tun, err := protectedTUN(&sections.TUN, starter.TUN.Routes)
	if err != nil {
		return nil, err
	}
	listeners, err := protectedListeners(&sections.Listeners, starter.TUN.Routes)
	if err != nil {
		return nil, err
	}
	if tun == nil && listeners == nil {
		return input, nil
	}
	if tun != nil {
		setYAMLField(root, "tun", tun)
	}
	if listeners != nil {
		setYAMLField(root, "listeners", listeners)
	}
	return yaml.Marshal(root)
}

func protectedTUN(original *yaml.Node, required []string) (*yaml.Node, error) {
	source := yamlValue(original)
	if source.Kind == 0 || source.Tag == "!!null" {
		source = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	if source.Kind != yaml.MappingNode {
		return nil, errors.New("Mihomo TUN settings must be a YAML mapping")
	}
	var existing tunExclusions
	if err := source.Decode(&existing); err != nil {
		return nil, fmt.Errorf("read TUN route exclusions: %w", err)
	}

	routes := existing.Routes
	for _, addresses := range [][]string{existing.LegacyIPv4, existing.LegacyIPv6, required} {
		for _, address := range addresses {
			if !slices.Contains(routes, address) {
				routes = append(routes, address)
			}
		}
	}
	if len(routes) == len(existing.Routes) {
		return nil, nil
	}
	var list yaml.Node
	if err := list.Encode(routes); err != nil {
		return nil, fmt.Errorf("encode TUN route exclusions: %w", err)
	}
	result := *source
	result.Content = slices.Clone(source.Content)
	setYAMLField(&result, "route-exclude-address", &list)
	return &result, nil
}

func protectedListeners(original *yaml.Node, required []string) (*yaml.Node, error) {
	source := yamlValue(original)
	if source.Kind == 0 || source.Tag == "!!null" {
		return nil, nil
	}
	if source.Kind != yaml.SequenceNode {
		return nil, errors.New("Mihomo listeners must be a YAML sequence")
	}
	result := *source
	changed := false
	for i, listener := range source.Content {
		var entry struct {
			Type string `yaml:"type"`
		}
		if err := listener.Decode(&entry); err != nil {
			return nil, fmt.Errorf("read Mihomo listener %d: %w", i+1, err)
		}
		if !strings.EqualFold(entry.Type, "tun") {
			continue
		}
		protected, err := protectedTUN(listener, required)
		if err != nil {
			return nil, fmt.Errorf("protect TUN listener %d: %w", i+1, err)
		}
		if protected != nil {
			if !changed {
				result.Content = slices.Clone(source.Content)
				changed = true
			}
			protected.Anchor = listener.Anchor
			result.Content[i] = protected
		}
	}
	if !changed {
		return nil, nil
	}
	return &result, nil
}

func yamlValue(node *yaml.Node) *yaml.Node {
	for node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	return node
}

func setYAMLField(mapping *yaml.Node, name string, value *yaml.Node) {
	for i := 0; i < len(mapping.Content); i += 2 {
		if mapping.Content[i].Tag == "!!str" && mapping.Content[i].Value == name {
			value.Anchor = mapping.Content[i+1].Anchor
			mapping.Content[i+1] = value
			return
		}
	}
	value.Anchor = ""
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, value)
}

func writeProtectedConfig(source, destination string) error {
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	protected, err := protectConfig(content)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(destination), ".mihomo-config-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(protected)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), destination)
}
