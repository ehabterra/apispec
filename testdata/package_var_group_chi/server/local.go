package server

func RegisterLocal() {
	API.Get("/same", OK)
	V2.Get("/routed", OK)
	Ambig.Get("/ambig", OK)
	Wired.Get("/wired-same", OK)
	Discarded.Get("/secret", OK)
}
