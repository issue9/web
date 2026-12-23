// 当前文件由 web 生成，请勿手动编辑！

package compressors

var (
	zstdInitData    = []byte{40, 181, 47, 253, 4, 104, 1, 0, 0, 153, 233, 216, 81}
	gzipInitData    = []byte{31, 139, 8, 0, 0, 0, 0, 0, 0, 255, 0, 0, 0, 255, 255, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	deflateInitData = []byte{0, 0, 0, 255, 255, 3, 0}
	lzwInitData     = []byte{44}
	brotliInitData  = []byte{107, 0, 3}
)
