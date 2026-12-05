package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

func patchClientConfig(before, after, source []byte) ([]byte, bool, error) {
	var oldDoc, newDoc, sourceDoc yaml.Node
	for _, item := range []struct {
		data []byte
		doc  *yaml.Node
	}{{before, &oldDoc}, {after, &newDoc}, {source, &sourceDoc}} {
		if err := yaml.Unmarshal(item.data, item.doc); err != nil {
			return nil, false, fmt.Errorf("parse client config: %w", err)
		}
		if len(item.doc.Content) == 0 || item.doc.Content[0].Kind != yaml.MappingNode {
			return nil, false, fmt.Errorf("client config root must be a mapping")
		}
	}
	changes := make(map[string]*yaml.Node)
	collectClientConfigChanges(oldDoc.Content[0], newDoc.Content[0], nil, changes)
	if len(changes) == 0 {
		return source, false, nil
	}
	for path, value := range changes {
		setClientConfigPath(sourceDoc.Content[0], strings.Split(path, "."), value)
	}
	updated, err := yaml.Marshal(&sourceDoc)
	if err != nil {
		return nil, false, fmt.Errorf("encode client config: %w", err)
	}
	return updated, true, nil
}

func collectClientConfigChanges(before, after *yaml.Node, path []string, changes map[string]*yaml.Node) {
	if equalClientConfigNodes(before, after) {
		return
	}
	if before != nil && after != nil && before.Kind == yaml.MappingNode && after.Kind == yaml.MappingNode {
		keys := make(map[string]struct{})
		for index := 0; index+1 < len(before.Content); index += 2 {
			keys[before.Content[index].Value] = struct{}{}
		}
		for index := 0; index+1 < len(after.Content); index += 2 {
			keys[after.Content[index].Value] = struct{}{}
		}
		for key := range keys {
			collectClientConfigChanges(clientConfigMapValue(before, key), clientConfigMapValue(after, key), append(append([]string(nil), path...), key), changes)
		}
		return
	}
	if len(path) == 0 {
		return
	}
	changes[strings.Join(path, ".")] = cloneClientConfigNode(after)
}

func equalClientConfigNodes(left, right *yaml.Node) bool {
	if left == nil || right == nil {
		return left == right
	}
	if left.Kind != right.Kind || left.Tag != right.Tag || left.Value != right.Value || len(left.Content) != len(right.Content) {
		return false
	}
	for index := range left.Content {
		if !equalClientConfigNodes(left.Content[index], right.Content[index]) {
			return false
		}
	}
	return true
}

func clientConfigMapValue(mapping *yaml.Node, key string) *yaml.Node {
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			return mapping.Content[index+1]
		}
	}
	return nil
}

func setClientConfigPath(mapping *yaml.Node, path []string, value *yaml.Node) {
	if len(path) == 0 {
		return
	}
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value != path[0] {
			continue
		}
		if len(path) == 1 {
			if value == nil {
				mapping.Content = append(mapping.Content[:index], mapping.Content[index+2:]...)
				return
			}
			replacement := cloneClientConfigNode(value)
			copyClientConfigComments(replacement, mapping.Content[index+1])
			mapping.Content[index+1] = replacement
			return
		}
		if mapping.Content[index+1].Kind != yaml.MappingNode {
			mapping.Content[index+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		}
		setClientConfigPath(mapping.Content[index+1], path[1:], value)
		return
	}
	if value == nil {
		return
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: path[0]}
	if len(path) == 1 {
		mapping.Content = append(mapping.Content, key, cloneClientConfigNode(value))
		return
	}
	child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	mapping.Content = append(mapping.Content, key, child)
	setClientConfigPath(child, path[1:], value)
}

func cloneClientConfigNode(node *yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	copyNode := *node
	copyNode.Content = make([]*yaml.Node, len(node.Content))
	for index, child := range node.Content {
		copyNode.Content[index] = cloneClientConfigNode(child)
	}
	return &copyNode
}

func copyClientConfigComments(target, source *yaml.Node) {
	if target.HeadComment == "" {
		target.HeadComment = source.HeadComment
	}
	if target.LineComment == "" {
		target.LineComment = source.LineComment
	}
	if target.FootComment == "" {
		target.FootComment = source.FootComment
	}
}

func writeClientConfigAtomic(path string, data []byte, mode os.FileMode) (resultErr error) {
	dir := filepath.Dir(path)
	temporary, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() {
		if err := os.Remove(temporaryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			resultErr = errors.Join(resultErr, err)
		}
	}()
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	syncErr := directory.Sync()
	closeErr := directory.Close()
	return errors.Join(syncErr, closeErr)
}
