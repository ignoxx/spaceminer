package htmluiprototype

import "math"

type Box struct {
	X, Y, W, H              float32
	ContentX, ContentY      float32
	ContentW, ContentH      float32
	Margin, Padding, Border pixelEdges
}

func (b Box) Contains(x, y float32) bool {
	return x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H
}

type pixelEdges struct {
	Top, Right, Bottom, Left float32
}

type TextMeasurer interface {
	Measure(node *Node, maxWidth float32) (width, height float32)
}

type LayoutEngine struct {
	Viewport Box
	Measure  TextMeasurer
}

func (l *LayoutEngine) Layout(doc *Document, width, height float32) {
	l.Viewport = Box{W: width, H: height, ContentW: width, ContentH: height}
	l.layoutAssigned(doc.Root, Box{X: 0, Y: 0, W: width, H: height})
}

func (l *LayoutEngine) layoutAssigned(node *Node, assigned Box) {
	if node.Style.Display == displayNone || !node.Style.Visibility {
		node.Box = Box{}
		return
	}
	fontSize := l.fontSize(node)
	padding := l.resolveEdges(node.Style.Padding, assigned.W, assigned.H, fontSize)
	margin := l.resolveEdges(node.Style.Margin, assigned.W, assigned.H, fontSize)
	border := pixelEdges{
		Top: l.resolve(node.Style.Border.Width, assigned.W, fontSize), Right: l.resolve(node.Style.Border.Width, assigned.W, fontSize),
		Bottom: l.resolve(node.Style.Border.Width, assigned.W, fontSize), Left: l.resolve(node.Style.Border.Width, assigned.W, fontSize),
	}
	if left := l.resolve(node.Style.BorderLeft.Width, assigned.W, fontSize); left > border.Left {
		border.Left = left
	}
	node.Box = assigned
	node.Box.Margin, node.Box.Padding, node.Box.Border = margin, padding, border
	node.Box.ContentX = assigned.X + border.Left + padding.Left
	node.Box.ContentY = assigned.Y + border.Top + padding.Top
	node.Box.ContentW = max(float32(0), assigned.W-border.Left-border.Right-padding.Left-padding.Right)
	node.Box.ContentH = max(float32(0), assigned.H-border.Top-border.Bottom-padding.Top-padding.Bottom)

	switch node.Style.Display {
	case displayFlex:
		l.layoutFlex(node)
	case displayGrid:
		l.layoutGrid(node)
	default:
		l.layoutBlock(node)
	}
	l.layoutPositioned(node)
}

func (l *LayoutEngine) layoutBlock(node *Node) {
	y := node.Box.ContentY
	for _, child := range node.Children {
		if child.Style.Display == displayNone || child.Style.Position != positionRelative {
			continue
		}
		fontSize := l.fontSize(child)
		margin := l.resolveEdges(child.Style.Margin, node.Box.ContentW, node.Box.ContentH, fontSize)
		availableW := max(float32(0), node.Box.ContentW-margin.Left-margin.Right)
		intrinsicW, intrinsicH := l.intrinsicSize(child, availableW)
		width := l.resolvedOr(child.Style.Width, node.Box.ContentW, intrinsicW, fontSize)
		if child.Style.Width.Unit == unitAuto {
			width = availableW
		}
		height := l.resolvedOr(child.Style.Height, node.Box.ContentH, intrinsicH, fontSize)
		width, height = l.clampSize(child, width, height, node.Box.ContentW, node.Box.ContentH)
		y += margin.Top
		l.layoutAssigned(child, Box{X: node.Box.ContentX + margin.Left, Y: y, W: width, H: height})
		y += height + margin.Bottom
	}
}

type flexItem struct {
	node              *Node
	main, cross       float32
	marginMainBefore  float32
	marginMainAfter   float32
	marginCrossBefore float32
	marginCrossAfter  float32
	grow, shrink      float32
}

type flexLine struct {
	items []flexItem
	main  float32
	cross float32
}

type gridPlacement struct {
	node                *Node
	column, row         int
	columnSpan, rowSpan int
}

func (l *LayoutEngine) layoutFlex(node *Node) {
	isRow := node.Style.FlexDirection == directionRow
	mainAvailable, crossAvailable := node.Box.ContentW, node.Box.ContentH
	if !isRow {
		mainAvailable, crossAvailable = node.Box.ContentH, node.Box.ContentW
	}
	gap := l.resolve(node.Style.Gap, mainAvailable, l.fontSize(node))
	if isRow && node.Style.ColumnGap.Unit != unitAuto {
		gap = l.resolve(node.Style.ColumnGap, mainAvailable, l.fontSize(node))
	}
	if !isRow && node.Style.RowGap.Unit != unitAuto {
		gap = l.resolve(node.Style.RowGap, mainAvailable, l.fontSize(node))
	}
	items := make([]flexItem, 0, len(node.Children))
	for _, child := range node.Children {
		if child.Style.Display == displayNone || child.Style.Position != positionRelative {
			continue
		}
		fontSize := l.fontSize(child)
		margin := l.resolveEdges(child.Style.Margin, node.Box.ContentW, node.Box.ContentH, fontSize)
		intrinsicW, intrinsicH := l.intrinsicSize(child, node.Box.ContentW)
		width := l.resolvedOr(child.Style.Width, node.Box.ContentW, intrinsicW, fontSize)
		height := l.resolvedOr(child.Style.Height, node.Box.ContentH, intrinsicH, fontSize)
		if child.Style.AspectRatio > 0 {
			if child.Style.Width.Unit == unitAuto && child.Style.Height.Unit != unitAuto {
				width = height * child.Style.AspectRatio
			}
			if child.Style.Height.Unit == unitAuto && child.Style.Width.Unit != unitAuto {
				height = width / child.Style.AspectRatio
			}
		}
		width, height = l.clampSize(child, width, height, node.Box.ContentW, node.Box.ContentH)
		item := flexItem{node: child, grow: child.Style.FlexGrow, shrink: child.Style.FlexShrink}
		if isRow {
			item.main, item.cross = width, height
			item.marginMainBefore, item.marginMainAfter = margin.Left, margin.Right
			item.marginCrossBefore, item.marginCrossAfter = margin.Top, margin.Bottom
			if child.Style.FlexBasis.Unit != unitAuto {
				item.main = l.resolve(child.Style.FlexBasis, mainAvailable, fontSize)
			}
		} else {
			item.main, item.cross = height, width
			item.marginMainBefore, item.marginMainAfter = margin.Top, margin.Bottom
			item.marginCrossBefore, item.marginCrossAfter = margin.Left, margin.Right
			if child.Style.FlexBasis.Unit != unitAuto {
				item.main = l.resolve(child.Style.FlexBasis, mainAvailable, fontSize)
			}
		}
		items = append(items, item)
	}
	lines := []flexLine{{}}
	for _, item := range items {
		line := &lines[len(lines)-1]
		needed := item.main + item.marginMainBefore + item.marginMainAfter
		if len(line.items) > 0 {
			needed += gap
		}
		if node.Style.FlexWrap == wrap && len(line.items) > 0 && line.main+needed > mainAvailable {
			lines = append(lines, flexLine{})
			line = &lines[len(lines)-1]
			needed -= gap
		}
		line.items = append(line.items, item)
		line.main += needed
		line.cross = max(line.cross, item.cross+item.marginCrossBefore+item.marginCrossAfter)
	}
	if len(items) == 0 {
		return
	}
	totalCross := float32(0)
	for _, line := range lines {
		totalCross += line.cross
	}
	if len(lines) == 1 {
		lines[0].cross = crossAvailable
		totalCross = crossAvailable
	}
	crossCursor := float32(0)
	if totalCross < crossAvailable && len(lines) > 1 {
		extra := (crossAvailable - totalCross) / float32(len(lines))
		for i := range lines {
			lines[i].cross += extra
		}
	}
	for lineIndex := range lines {
		line := &lines[lineIndex]
		free := mainAvailable - line.main
		if free != 0 {
			totalFactor := float32(0)
			for _, item := range line.items {
				if free > 0 {
					totalFactor += item.grow
				} else {
					totalFactor += item.shrink * max(float32(1), item.main)
				}
			}
			if totalFactor > 0 {
				for i := range line.items {
					factor := line.items[i].grow
					if free < 0 {
						factor = line.items[i].shrink * max(float32(1), line.items[i].main)
					}
					delta := free * factor / totalFactor
					line.items[i].main = max(float32(0), line.items[i].main+delta)
					if isRow {
						line.items[i].main, _ = l.clampSize(line.items[i].node, line.items[i].main, line.items[i].cross, mainAvailable, crossAvailable)
					} else {
						_, line.items[i].main = l.clampSize(line.items[i].node, line.items[i].cross, line.items[i].main, crossAvailable, mainAvailable)
					}
				}
				free = 0
			}
		}
		mainCursor, distributedGap := justifyOffsets(node.Style.Justify, free, len(line.items), gap)
		for _, item := range line.items {
			mainCursor += item.marginMainBefore
			align := node.Style.AlignItems
			if item.node.Style.AlignSelf != alignStretch {
				align = item.node.Style.AlignSelf
			}
			crossSize := item.cross
			if align == alignStretch {
				crossSize = max(float32(0), line.cross-item.marginCrossBefore-item.marginCrossAfter)
			}
			crossPos := crossCursor + item.marginCrossBefore
			switch align {
			case alignCenter:
				crossPos = crossCursor + (line.cross-crossSize)/2
			case alignEnd:
				crossPos = crossCursor + line.cross - crossSize - item.marginCrossAfter
			}
			var childBox Box
			if isRow {
				childBox = Box{X: node.Box.ContentX + mainCursor, Y: node.Box.ContentY + crossPos, W: item.main, H: crossSize}
			} else {
				childBox = Box{X: node.Box.ContentX + crossPos, Y: node.Box.ContentY + mainCursor, W: crossSize, H: item.main}
			}
			l.layoutAssigned(item.node, childBox)
			mainCursor += item.main + item.marginMainAfter + distributedGap
		}
		crossCursor += line.cross
	}
}

func justifyOffsets(justify alignment, free float32, count int, baseGap float32) (offset, gap float32) {
	gap = baseGap
	if free <= 0 || count == 0 {
		return
	}
	switch justify {
	case alignCenter:
		offset = free / 2
	case alignEnd:
		offset = free
	case alignSpaceBetween:
		if count > 1 {
			gap += free / float32(count-1)
		}
	case alignSpaceAround:
		gap += free / float32(count)
		offset = (gap - baseGap) / 2
	case alignSpaceEvenly:
		gap += free / float32(count+1)
		offset = gap - baseGap
	}
	return
}

func (l *LayoutEngine) layoutGrid(node *Node) {
	normal := make([]*Node, 0, len(node.Children))
	for _, child := range node.Children {
		if child.Style.Display != displayNone && child.Style.Position == positionRelative {
			normal = append(normal, child)
		}
	}
	if len(normal) == 0 {
		return
	}
	columns := node.Style.GridColumns
	if len(columns) == 0 {
		columns = []GridTrack{{Length{1, unitFR}}}
	}
	placements, rowCount := planGrid(normal, len(columns))
	columnGap := l.resolve(node.Style.ColumnGap, node.Box.ContentW, l.fontSize(node))
	if node.Style.ColumnGap.Unit == unitAuto {
		columnGap = l.resolve(node.Style.Gap, node.Box.ContentW, l.fontSize(node))
	}
	rowGap := l.resolve(node.Style.RowGap, node.Box.ContentH, l.fontSize(node))
	if node.Style.RowGap.Unit == unitAuto {
		rowGap = l.resolve(node.Style.Gap, node.Box.ContentH, l.fontSize(node))
	}
	rows := node.Style.GridRows
	if len(rows) < rowCount {
		for len(rows) < rowCount {
			rows = append(rows, GridTrack{Length{1, unitFR}})
		}
	}
	columnSizes := l.resolveTracks(columns, node.Box.ContentW-columnGap*float32(len(columns)-1), node.Box.ContentW)
	rowSizes := l.resolveTracks(rows, node.Box.ContentH-rowGap*float32(len(rows)-1), node.Box.ContentH)
	columnOffsets, rowOffsets := trackOffsets(columnSizes, columnGap), trackOffsets(rowSizes, rowGap)
	for _, placement := range placements {
		child := placement.node
		column, row := placement.column, placement.row
		columnSpan := placement.columnSpan
		rowSpan := placement.rowSpan
		columnSpan = min(columnSpan, len(columns)-column)
		rowSpan = min(rowSpan, len(rows)-row)
		width, height := spanSize(columnSizes, column, columnSpan, columnGap), spanSize(rowSizes, row, rowSpan, rowGap)
		margin := l.resolveEdges(child.Style.Margin, width, height, l.fontSize(child))
		itemHeight := max(float32(0), height-margin.Top-margin.Bottom)
		itemY := node.Box.ContentY + rowOffsets[row] + margin.Top
		align := node.Style.AlignItems
		if child.Style.AlignSelf != alignStretch {
			align = child.Style.AlignSelf
		}
		if align != alignStretch {
			_, intrinsicHeight := l.intrinsicSize(child, max(float32(0), width-margin.Left-margin.Right))
			itemHeight = l.resolvedOr(child.Style.Height, height, intrinsicHeight, l.fontSize(child))
			_, itemHeight = l.clampSize(child, width, itemHeight, width, height)
			itemHeight = min(itemHeight, max(float32(0), height-margin.Top-margin.Bottom))
			if align == alignCenter {
				itemY = node.Box.ContentY + rowOffsets[row] + (height-itemHeight)/2
			} else if align == alignEnd {
				itemY = node.Box.ContentY + rowOffsets[row] + height - itemHeight - margin.Bottom
			}
		}
		l.layoutAssigned(child, Box{X: node.Box.ContentX + columnOffsets[column] + margin.Left, Y: itemY, W: max(float32(0), width-margin.Left-margin.Right), H: itemHeight})
	}
}

// planGrid performs the useful row-major part of CSS grid auto-placement while
// respecting explicitly positioned and spanning items. A negative start means
// "auto"; zero is the first CSS grid line after converting from one-based CSS.
func planGrid(nodes []*Node, columnCount int) ([]gridPlacement, int) {
	columnCount = max(1, columnCount)
	occupied := map[[2]int]bool{}
	placements := make([]gridPlacement, 0, len(nodes))
	maxRow := 1
	fits := func(column, row, columnSpan, rowSpan int) bool {
		if column < 0 || row < 0 || column+columnSpan > columnCount {
			return false
		}
		for y := row; y < row+rowSpan; y++ {
			for x := column; x < column+columnSpan; x++ {
				if occupied[[2]int{x, y}] {
					return false
				}
			}
		}
		return true
	}
	for _, child := range nodes {
		columnSpan := min(columnCount, max(1, child.Style.GridColumnSpan))
		rowSpan := max(1, child.Style.GridRowSpan)
		column, row := child.Style.GridColumnStart, child.Style.GridRowStart
		if column >= columnCount {
			column = columnCount - 1
		}
		if column >= 0 && column+columnSpan > columnCount {
			columnSpan = columnCount - column
		}
		if column < 0 || row < 0 {
			for candidateRow := max(0, row); ; candidateRow++ {
				startColumn, endColumn := 0, columnCount-columnSpan
				if column >= 0 {
					startColumn, endColumn = column, column
				}
				found := false
				for candidateColumn := startColumn; candidateColumn <= endColumn; candidateColumn++ {
					if fits(candidateColumn, candidateRow, columnSpan, rowSpan) {
						column, row, found = candidateColumn, candidateRow, true
						break
					}
				}
				if found {
					break
				}
			}
		}
		for y := row; y < row+rowSpan; y++ {
			for x := column; x < column+columnSpan; x++ {
				occupied[[2]int{x, y}] = true
			}
		}
		placements = append(placements, gridPlacement{child, column, row, columnSpan, rowSpan})
		maxRow = max(maxRow, row+rowSpan)
	}
	return placements, maxRow
}

func (l *LayoutEngine) resolveTracks(tracks []GridTrack, available, parent float32) []float32 {
	result := make([]float32, len(tracks))
	frTotal, used := float32(0), float32(0)
	for i, track := range tracks {
		if track.Length.Unit == unitFR {
			frTotal += track.Length.Value
			continue
		}
		value := l.resolve(track.Length, parent, 16)
		if math.IsNaN(float64(value)) {
			value = 0
		}
		result[i], used = value, used+value
	}
	remaining := max(float32(0), available-used)
	if frTotal > 0 {
		for i, track := range tracks {
			if track.Length.Unit == unitFR {
				result[i] = remaining * track.Length.Value / frTotal
			}
		}
	}
	return result
}

func trackOffsets(sizes []float32, gap float32) []float32 {
	result := make([]float32, len(sizes))
	for i := 1; i < len(sizes); i++ {
		result[i] = result[i-1] + sizes[i-1] + gap
	}
	return result
}
func spanSize(sizes []float32, start, span int, gap float32) float32 {
	total := gap * float32(max(0, span-1))
	for i := start; i < start+span; i++ {
		total += sizes[i]
	}
	return total
}

func (l *LayoutEngine) layoutPositioned(node *Node) {
	for _, child := range node.Children {
		if child.Style.Display == displayNone || child.Style.Position == positionRelative {
			continue
		}
		container := node.Box
		if child.Style.Position == positionFixed {
			container = l.Viewport
		}
		fontSize := l.fontSize(child)
		margin := l.resolveEdges(child.Style.Margin, container.ContentW, container.ContentH, fontSize)
		left, right := l.resolve(child.Style.Left, container.ContentW, fontSize), l.resolve(child.Style.Right, container.ContentW, fontSize)
		top, bottom := l.resolve(child.Style.Top, container.ContentH, fontSize), l.resolve(child.Style.Bottom, container.ContentH, fontSize)
		intrinsicW, intrinsicH := l.intrinsicSize(child, container.ContentW)
		width := l.resolvedOr(child.Style.Width, container.ContentW, intrinsicW, fontSize)
		height := l.resolvedOr(child.Style.Height, container.ContentH, intrinsicH, fontSize)
		if child.Style.Width.Unit == unitAuto && !math.IsNaN(float64(left)) && !math.IsNaN(float64(right)) {
			width = container.ContentW - left - right
		}
		if child.Style.Height.Unit == unitAuto && !math.IsNaN(float64(top)) && !math.IsNaN(float64(bottom)) {
			height = container.ContentH - top - bottom
		}
		if math.IsNaN(float64(width)) {
			width = intrinsicW
		}
		if math.IsNaN(float64(height)) {
			height = intrinsicH
		}
		x, y := container.ContentX, container.ContentY
		if !math.IsNaN(float64(left)) {
			x += left + margin.Left
		} else if !math.IsNaN(float64(right)) {
			x += container.ContentW - right - width - margin.Right
		}
		if !math.IsNaN(float64(top)) {
			y += top + margin.Top
		} else if !math.IsNaN(float64(bottom)) {
			y += container.ContentH - bottom - height - margin.Bottom
		}
		l.layoutAssigned(child, Box{X: x, Y: y, W: width, H: height})
	}
}

func (l *LayoutEngine) intrinsicSize(node *Node, maxWidth float32) (float32, float32) {
	if node.Style.Display == displayNone {
		return 0, 0
	}
	fontSize := l.fontSize(node)
	padding := l.resolveEdges(node.Style.Padding, maxWidth, l.Viewport.H, fontSize)
	border := l.resolve(node.Style.Border.Width, maxWidth, fontSize) * 2
	if node.Kind == textNode || node.Tag == "input" || node.Tag == "select" || node.Tag == "progress" || node.Tag == "meter" {
		if l.Measure != nil {
			width, height := l.Measure.Measure(node, max(float32(0), maxWidth-padding.Left-padding.Right-border))
			return l.clampSize(node, width+padding.Left+padding.Right+border, height+padding.Top+padding.Bottom+border, maxWidth, l.Viewport.H)
		}
		return l.clampSize(node, 80+padding.Left+padding.Right+border, fontSize*1.4+padding.Top+padding.Bottom+border, maxWidth, l.Viewport.H)
	}
	gap := l.resolve(node.Style.Gap, maxWidth, fontSize)
	if node.Style.Display == displayGrid {
		return l.intrinsicGridSize(node, maxWidth, padding, border)
	}
	width, height := float32(0), float32(0)
	count := 0
	for _, child := range node.Children {
		if child.Style.Display == displayNone || child.Style.Position != positionRelative {
			continue
		}
		childW, childH := l.intrinsicSize(child, maxWidth)
		margin := l.resolveEdges(child.Style.Margin, maxWidth, l.Viewport.H, l.fontSize(child))
		childW += margin.Left + margin.Right
		childH += margin.Top + margin.Bottom
		if node.Style.Display == displayFlex && node.Style.FlexDirection == directionRow {
			width += childW
			height = max(height, childH)
		} else {
			width = max(width, childW)
			height += childH
		}
		count++
	}
	if count > 1 {
		if node.Style.Display == displayFlex && node.Style.FlexDirection == directionRow {
			width += gap * float32(count-1)
		} else {
			height += gap * float32(count-1)
		}
	}
	width += padding.Left + padding.Right + border
	height += padding.Top + padding.Bottom + border
	if resolved := l.resolve(node.Style.Width, maxWidth, fontSize); !math.IsNaN(float64(resolved)) {
		width = resolved
	}
	if resolved := l.resolve(node.Style.Height, l.Viewport.H, fontSize); !math.IsNaN(float64(resolved)) {
		height = resolved
	}
	return l.clampSize(node, width, height, maxWidth, l.Viewport.H)
}

func (l *LayoutEngine) intrinsicGridSize(node *Node, maxWidth float32, padding pixelEdges, border float32) (float32, float32) {
	children := make([]*Node, 0, len(node.Children))
	for _, child := range node.Children {
		if child.Style.Display != displayNone && child.Style.Position == positionRelative {
			children = append(children, child)
		}
	}
	columnCount := max(1, len(node.Style.GridColumns))
	placements, rowCount := planGrid(children, columnCount)
	rowHeights := make([]float32, rowCount)
	columnWidths := make([]float32, columnCount)
	contentWidth := max(float32(0), maxWidth-padding.Left-padding.Right-border)
	columnGap := l.resolve(node.Style.ColumnGap, contentWidth, l.fontSize(node))
	if node.Style.ColumnGap.Unit == unitAuto {
		columnGap = l.resolve(node.Style.Gap, contentWidth, l.fontSize(node))
	}
	availableColumnWidth := max(float32(0), (contentWidth-columnGap*float32(columnCount-1))/float32(columnCount))
	for _, placement := range placements {
		childWidth, childHeight := l.intrinsicSize(placement.node, availableColumnWidth*float32(placement.columnSpan))
		margin := l.resolveEdges(placement.node.Style.Margin, contentWidth, l.Viewport.H, l.fontSize(placement.node))
		childWidth += margin.Left + margin.Right
		childHeight += margin.Top + margin.Bottom
		perColumn := childWidth / float32(placement.columnSpan)
		for column := placement.column; column < placement.column+placement.columnSpan; column++ {
			columnWidths[column] = max(columnWidths[column], perColumn)
		}
		perRow := childHeight / float32(placement.rowSpan)
		for row := placement.row; row < placement.row+placement.rowSpan; row++ {
			rowHeights[row] = max(rowHeights[row], perRow)
		}
	}
	for index, track := range node.Style.GridColumns {
		if track.Length.Unit != unitFR {
			columnWidths[index] = l.resolve(track.Length, contentWidth, l.fontSize(node))
		}
	}
	for index, track := range node.Style.GridRows {
		if index >= len(rowHeights) {
			break
		}
		if track.Length.Unit != unitFR {
			rowHeights[index] = l.resolve(track.Length, l.Viewport.H, l.fontSize(node))
		}
	}
	rowGap := l.resolve(node.Style.RowGap, l.Viewport.H, l.fontSize(node))
	if node.Style.RowGap.Unit == unitAuto {
		rowGap = l.resolve(node.Style.Gap, l.Viewport.H, l.fontSize(node))
	}
	width := padding.Left + padding.Right + border + sumFloat32(columnWidths) + columnGap*float32(max(0, len(columnWidths)-1))
	height := padding.Top + padding.Bottom + border + sumFloat32(rowHeights) + rowGap*float32(max(0, len(rowHeights)-1))
	if resolved := l.resolve(node.Style.Width, maxWidth, l.fontSize(node)); !math.IsNaN(float64(resolved)) {
		width = resolved
	}
	if resolved := l.resolve(node.Style.Height, l.Viewport.H, l.fontSize(node)); !math.IsNaN(float64(resolved)) {
		height = resolved
	}
	return l.clampSize(node, width, height, maxWidth, l.Viewport.H)
}

func sumFloat32(values []float32) float32 {
	total := float32(0)
	for _, value := range values {
		total += value
	}
	return total
}

func (l *LayoutEngine) resolveEdges(edges Edges, width, height, fontSize float32) pixelEdges {
	return pixelEdges{l.zero(edges.Top, height, fontSize), l.zero(edges.Right, width, fontSize), l.zero(edges.Bottom, height, fontSize), l.zero(edges.Left, width, fontSize)}
}
func (l *LayoutEngine) zero(value Length, parent, fontSize float32) float32 {
	resolved := l.resolve(value, parent, fontSize)
	if math.IsNaN(float64(resolved)) {
		return 0
	}
	return resolved
}
func (l *LayoutEngine) resolve(value Length, parent, fontSize float32) float32 {
	viewport := l.Viewport.W
	if value.Unit == unitVH {
		viewport = l.Viewport.H
	}
	return resolveLength(value, parent, viewport, fontSize)
}
func (l *LayoutEngine) resolvedOr(value Length, parent, fallback, fontSize float32) float32 {
	resolved := l.resolve(value, parent, fontSize)
	if math.IsNaN(float64(resolved)) {
		return fallback
	}
	return resolved
}
func (l *LayoutEngine) fontSize(node *Node) float32 {
	if node == nil {
		return 16
	}
	parent := float32(16)
	if node.Parent != nil {
		parent = l.fontSize(node.Parent)
	}
	resolved := resolveLength(node.Style.FontSize, parent, l.Viewport.W, parent)
	if math.IsNaN(float64(resolved)) {
		return parent
	}
	return resolved
}
func (l *LayoutEngine) clampSize(node *Node, width, height, parentW, parentH float32) (float32, float32) {
	fontSize := l.fontSize(node)
	if value := l.resolve(node.Style.MinWidth, parentW, fontSize); !math.IsNaN(float64(value)) {
		width = max(width, value)
	}
	if value := l.resolve(node.Style.MaxWidth, parentW, fontSize); !math.IsNaN(float64(value)) {
		width = min(width, value)
	}
	if value := l.resolve(node.Style.MinHeight, parentH, fontSize); !math.IsNaN(float64(value)) {
		height = max(height, value)
	}
	if value := l.resolve(node.Style.MaxHeight, parentH, fontSize); !math.IsNaN(float64(value)) {
		height = min(height, value)
	}
	return width, height
}
