package store

import "sync/atomic"

// Chain 是一条逻辑命令通道（如一次搜索）：后发请求会丢弃先前请求的过期结果。
type Chain struct {
	seq atomic.Int64
}

func NewChain() *Chain { return &Chain{} }

// Run 在 goroutine 中执行 work，并把结果经 post 调回主线程；
// 若执行期间有更晚的请求发出，本次结果被丢弃。
func Run[T any](c *Chain, post func(func()), work func() (T, error), apply func(T, error)) {
	seq := c.seq.Add(1)
	go func() {
		value, err := work()
		post(func() {
			if c.seq.Load() != seq {
				return
			}
			apply(value, err)
		})
	}()
}
