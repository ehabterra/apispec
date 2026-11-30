package server

func RegisterLocal() {
	API.GET("/same", OK)
	Ambig.GET("/ambig", OK)
}
