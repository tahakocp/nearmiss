package nearmiss

// Merge keeps one element set per catalog number, the one with the latest epoch.
func Merge(lists ...[]Object) []Object {
	at := map[int]int{}
	var out []Object
	for _, l := range lists {
		for _, o := range l {
			if p, ok := at[o.CatNum]; ok {
				if o.Epoch.After(out[p].Epoch) {
					out[p] = o
				}
				continue
			}
			at[o.CatNum] = len(out)
			out = append(out, o)
		}
	}
	return out
}
