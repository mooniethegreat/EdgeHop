package input

// Map macOS physical key positions back to the corresponding Windows key.
var WindowsKey = func() map[uint16]int32 {
	m := make(map[uint16]int32, len(Keys))
	for vk, code := range Keys {
		m[code] = vk
	}
	return m
}()
