package main

// #include <stdlib.h>
import "C"
import "encoding/json"

//export SideSnapshot
func SideSnapshot() *C.char {
	data, _ := json.Marshal(loadSnapshot())
	return C.CString(string(data))
}
func main() {}
