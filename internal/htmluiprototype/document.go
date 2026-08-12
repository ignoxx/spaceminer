// Package htmluiprototype is a throwaway HTML/CSS authoring experiment for
// Ebitengine. It is intentionally isolated from the connected game client.
package htmluiprototype

import (
	"fmt"
	"io"
	"strings"

	"golang.org/x/net/html"
)

type nodeKind uint8

const (
	elementNode nodeKind = iota
	textNode
)

// Node is the small retained tree used by the prototype. Source is retained so
// {{model.bindings}} can be refreshed without reparsing authored HTML.
type Node struct {
	Kind        nodeKind
	Tag         string
	ID          string
	Classes     []string
	Attrs       map[string]string
	SourceAttrs map[string]string
	SourceText  string
	Text        string
	Parent      *Node
	Children    []*Node
	Style       Style
	Box         Box
	ScrollY     float32
	order       int
}

func (n *Node) Attr(name string) string {
	if n == nil {
		return ""
	}
	return n.Attrs[strings.ToLower(name)]
}

func (n *Node) HasAttr(name string) bool {
	if n == nil {
		return false
	}
	_, ok := n.Attrs[strings.ToLower(name)]
	return ok
}

func (n *Node) HasClass(class string) bool {
	for _, candidate := range n.Classes {
		if candidate == class {
			return true
		}
	}
	return false
}

func (n *Node) AddClass(class string) {
	if class == "" || n.HasClass(class) {
		return
	}
	n.Classes = append(n.Classes, class)
	n.Attrs["class"] = strings.Join(n.Classes, " ")
}

func (n *Node) RemoveClass(class string) {
	for i, candidate := range n.Classes {
		if candidate != class {
			continue
		}
		n.Classes = append(n.Classes[:i], n.Classes[i+1:]...)
		n.Attrs["class"] = strings.Join(n.Classes, " ")
		return
	}
}

func (n *Node) SetAttr(name, value string) {
	name = strings.ToLower(name)
	if n.Attrs == nil {
		n.Attrs = map[string]string{}
	}
	n.Attrs[name] = value
	switch name {
	case "id":
		n.ID = value
	case "class":
		n.Classes = strings.Fields(value)
	}
}

func (n *Node) Walk(fn func(*Node)) {
	if n == nil {
		return
	}
	fn(n)
	for _, child := range n.Children {
		child.Walk(fn)
	}
}

func (n *Node) FindID(id string) *Node {
	var found *Node
	n.Walk(func(candidate *Node) {
		if found == nil && candidate.ID == id {
			found = candidate
		}
	})
	return found
}

func (n *Node) Focusable() bool {
	if n == nil || !n.effectivelyVisible() || n.HasAttr("disabled") {
		return false
	}
	if n.HasAttr("tabindex") {
		return n.Attr("tabindex") != "-1"
	}
	return n.Tag == "button" || n.Tag == "input" || n.Tag == "select"
}

func (n *Node) effectivelyVisible() bool {
	for current := n; current != nil; current = current.Parent {
		if current.Style.Display == displayNone || !current.Style.Visibility {
			return false
		}
	}
	return true
}

type Document struct {
	Root    *Node
	ByID    map[string]*Node
	Nodes   []*Node
	Model   map[string]string
	HTMLSrc string
}

func ParseHTML(r io.Reader) (*Document, error) {
	parsed, err := html.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("parse HTML: %w", err)
	}
	body := parsed
	for candidate := range parsed.Descendants() {
		if candidate.Type == html.ElementNode && candidate.Data == "body" {
			body = candidate
			break
		}
	}
	doc := &Document{ByID: map[string]*Node{}, Model: map[string]string{}}
	root := &Node{Kind: elementNode, Tag: "body", Attrs: map[string]string{}, SourceAttrs: map[string]string{}}
	for _, attr := range body.Attr {
		root.SetAttr(attr.Key, attr.Val)
		if strings.Contains(attr.Val, "{{") {
			root.SourceAttrs[strings.ToLower(attr.Key)] = attr.Val
		}
	}
	for child := body.FirstChild; child != nil; child = child.NextSibling {
		if converted := convertHTMLNode(child, root); converted != nil {
			root.Children = append(root.Children, converted)
		}
	}
	doc.Root = root
	doc.reindex()
	return doc, nil
}

func convertHTMLNode(source *html.Node, parent *Node) *Node {
	switch source.Type {
	case html.TextNode:
		value := collapseHTMLWhitespace(source.Data)
		if value == "" {
			return nil
		}
		return &Node{Kind: textNode, Tag: "#text", SourceText: value, Text: value, Parent: parent, Attrs: map[string]string{}, SourceAttrs: map[string]string{}}
	case html.ElementNode:
		n := &Node{Kind: elementNode, Tag: strings.ToLower(source.Data), Parent: parent, Attrs: map[string]string{}, SourceAttrs: map[string]string{}}
		for _, attr := range source.Attr {
			n.SetAttr(attr.Key, attr.Val)
			if strings.Contains(attr.Val, "{{") {
				n.SourceAttrs[strings.ToLower(attr.Key)] = attr.Val
			}
		}
		if n.Tag == "input" && n.Attr("value") != "" {
			n.SourceText = n.Attr("value")
			n.Text = n.SourceText
		}
		for child := source.FirstChild; child != nil; child = child.NextSibling {
			if converted := convertHTMLNode(child, n); converted != nil {
				n.Children = append(n.Children, converted)
			}
		}
		return n
	default:
		return nil
	}
}

func collapseHTMLWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func (d *Document) reindex() {
	d.ByID = map[string]*Node{}
	d.Nodes = d.Nodes[:0]
	order := 0
	d.Root.Walk(func(n *Node) {
		n.order = order
		order++
		d.Nodes = append(d.Nodes, n)
		if n.ID != "" {
			d.ByID[n.ID] = n
		}
	})
}

func (d *Document) Bind(model map[string]string) {
	if model != nil {
		d.Model = model
	}
	d.Root.Walk(func(n *Node) {
		if n.SourceText != "" {
			n.Text = interpolate(n.SourceText, d.Model)
		}
		for name, template := range n.SourceAttrs {
			n.Attrs[name] = interpolate(template, d.Model)
		}
	})
}

func interpolate(value string, model map[string]string) string {
	for {
		start := strings.Index(value, "{{")
		if start < 0 {
			return value
		}
		endOffset := strings.Index(value[start+2:], "}}")
		if endOffset < 0 {
			return value
		}
		end := start + 2 + endOffset
		key := strings.TrimSpace(value[start+2 : end])
		value = value[:start] + model[key] + value[end+2:]
	}
}
