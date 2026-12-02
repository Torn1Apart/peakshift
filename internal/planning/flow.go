package planning

import (
	"container/heap"
	"context"
	"math"
)

type flowGraph [][]flowEdge

type flowEdge struct {
	to        int
	reverse   int
	remaining int
	cost      int
}

func (graph flowGraph) addEdge(from, to, capacity, cost int) {
	forwardIndex := len(graph[from])
	reverseIndex := len(graph[to])
	graph[from] = append(graph[from], flowEdge{to: to, reverse: reverseIndex, remaining: capacity, cost: cost})
	graph[to] = append(graph[to], flowEdge{to: from, reverse: forwardIndex, cost: -cost})
}

type predecessor struct {
	node int
	edge int
}

func (graph flowGraph) minCostMaxFlow(ctx context.Context, source, sink int) error {
	distance := make([]int, len(graph))
	potential := make([]int, len(graph))
	path := make([]predecessor, len(graph))
	queue := make(visitQueue, 0, len(graph))
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		for node := range distance {
			distance[node] = math.MaxInt
		}
		distance[source] = 0
		queue = append(queue, visit{node: source})
		for queue.Len() > 0 {
			current := heap.Pop(&queue).(visit)
			if current.distance != distance[current.node] {
				continue
			}
			for index, edge := range graph[current.node] {
				if edge.remaining == 0 {
					continue
				}
				candidate := current.distance + edge.cost + potential[current.node] - potential[edge.to]
				if candidate < distance[edge.to] {
					distance[edge.to] = candidate
					path[edge.to] = predecessor{node: current.node, edge: index}
					heap.Push(&queue, visit{node: edge.to, distance: candidate})
				}
			}
		}
		if distance[sink] == math.MaxInt {
			return nil
		}
		for node, cost := range distance {
			if cost != math.MaxInt {
				potential[node] += cost
			}
		}

		blocks := math.MaxInt
		for node := sink; node != source; node = path[node].node {
			step := path[node]
			blocks = min(blocks, graph[step.node][step.edge].remaining)
		}
		for node := sink; node != source; node = path[node].node {
			step := path[node]
			edge := &graph[step.node][step.edge]
			edge.remaining -= blocks
			graph[node][edge.reverse].remaining += blocks
		}
	}
}

type visit struct {
	node     int
	distance int
}

type visitQueue []visit

func (queue visitQueue) Len() int { return len(queue) }

func (queue visitQueue) Less(i, j int) bool {
	if queue[i].distance == queue[j].distance {
		return queue[i].node < queue[j].node
	}
	return queue[i].distance < queue[j].distance
}

func (queue visitQueue) Swap(i, j int) { queue[i], queue[j] = queue[j], queue[i] }

func (queue *visitQueue) Push(item any) { *queue = append(*queue, item.(visit)) }

func (queue *visitQueue) Pop() any {
	last := len(*queue) - 1
	item := (*queue)[last]
	*queue = (*queue)[:last]
	return item
}
