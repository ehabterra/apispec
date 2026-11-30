package server

func RegisterLocal() {
	API.Get("/same", OK)
	Ambig.Get("/ambig", OK)
}
