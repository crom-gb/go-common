package algo

// Queue is a generic FIFO queue backed by a circular ring buffer.
// It grows automatically when full and shrinks when utilisation drops below 25%.
// All operations are O(1) amortised.
type Queue[T any] struct {
	buf  []T
	head int
	tail int
	len  int
}

const queueMinCap = 4

// NewQueue returns an empty Queue ready to use.
// An optional capacity hint rounds up to the next power of two to reduce
// early reallocations when the approximate size is known.
func NewQueue[T any](capacityHint ...int) *Queue[T] {
	c := queueMinCap
	if len(capacityHint) > 0 && capacityHint[0] > c {
		c = nextPow2(capacityHint[0])
	}
	return &Queue[T]{buf: make([]T, c)}
}

// Enqueue adds v to the back of the queue.
func (q *Queue[T]) Enqueue(v T) {
	if q.len == len(q.buf) {
		q.resize(len(q.buf) * 2)
	}
	q.buf[q.tail] = v
	q.tail = (q.tail + 1) & (len(q.buf) - 1)
	q.len++
}

// Dequeue removes and returns the front element.
// Returns the zero value and false if the queue is empty.
func (q *Queue[T]) Dequeue() (v T, ok bool) {
	if q.len == 0 {
		return v, false
	}
	v = q.buf[q.head]
	var zero T
	q.buf[q.head] = zero // clear slot so pointer types can be GC'd
q.head = (q.head + 1) & (len(q.buf) - 1)
q.len--
// Shrink to half when utilisation drops to 25%, floor at queueMinCap.
if q.len > 0 && q.len <= len(q.buf)/4 && len(q.buf)/2 >= queueMinCap {
q.resize(len(q.buf) / 2)
}
return v, true
}

// Peek returns the front element without removing it.
// Returns the zero value and false if the queue is empty.
func (q *Queue[T]) Peek() (v T, ok bool) {
if q.len == 0 {
return v, false
}
return q.buf[q.head], true
}

// Len returns the number of elements currently in the queue.
func (q *Queue[T]) Len() int { return q.len }

// IsEmpty reports whether the queue has no elements.
func (q *Queue[T]) IsEmpty() bool { return q.len == 0 }

// Clear removes all elements, retaining the underlying buffer for reuse.
func (q *Queue[T]) Clear() {
var zero T
for i := range q.buf {
q.buf[i] = zero
}
q.head, q.tail, q.len = 0, 0, 0
}

// resize copies all live elements into a new buffer of newCap length.
// newCap must be a power of two.
func (q *Queue[T]) resize(newCap int) {
dst := make([]T, newCap)
if q.head < q.tail {
copy(dst, q.buf[q.head:q.tail])
} else {
n := copy(dst, q.buf[q.head:])
copy(dst[n:], q.buf[:q.tail])
}
q.buf = dst
q.head = 0
q.tail = q.len
}

// nextPow2 returns the smallest power of two that is >= n.
func nextPow2(n int) int {
if n <= queueMinCap {
return queueMinCap
}
n--
n |= n >> 1
n |= n >> 2
n |= n >> 4
n |= n >> 8
n |= n >> 16
n |= n >> 32
return n + 1
}
