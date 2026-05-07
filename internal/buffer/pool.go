package buffer

import "sync"

const defaultSize = 4096

var pool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, 0, defaultSize)
		return &buf
	},
}

func Get() *[]byte {
	return pool.Get().(*[]byte)
}

func Put(buf *[]byte) {
	*buf = (*buf)[:0]
	pool.Put(buf)
}
