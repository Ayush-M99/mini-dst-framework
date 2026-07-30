package sim

import (
	"container/heap"
)

type EventQueue []Event

func (q EventQueue) Len() int { return len(q) }

func (q EventQueue) Less(i, j int) bool {
	if q[i].LogicalTime != q[j].LogicalTime {
		return q[i].LogicalTime < q[j].LogicalTime
	}
	return q[i].ID < q[j].ID
}

func (q EventQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
}

func (q *EventQueue) Push(x interface{}) {
	*q = append(*q, x.(Event))
}

func (q *EventQueue) Pop() interface{} {
	old := *q
	n := len(old)
	item := old[n-1]
	*q = old[0 : n-1]
	return item
}

func (q *EventQueue) PopEvent() Event {
	return heap.Pop(q).(Event)
}

func (q *EventQueue) PushEvent(ev Event) {
	heap.Push(q, ev)
}

func (q *EventQueue) Peek() Event {
	if len(*q) == 0 {
		return Event{}
	}
	return (*q)[0]
}

func (q *EventQueue) Empty() bool {
	return len(*q) == 0
}

func NewEventQueue() *EventQueue {
	q := make(EventQueue, 0)
	heap.Init(&q)
	return &q
}