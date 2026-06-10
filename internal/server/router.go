package server

import (
	"github.com/gin-contrib/pprof"
	"github.com/gin-gonic/gin"
)

// NewRouter wires the application routes and exposes pprof under /debug/pprof.
func NewRouter() *gin.Engine {
	configureRuntimeProfiles()

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	if err := router.SetTrustedProxies(nil); err != nil {
		panic(err)
	}

	router.GET("/ping", pingHandler)
	router.GET("/work", workHandler)
	router.GET("/cpu", cpuHandler)
	router.GET("/alloc", allocHandler)
	router.GET("/retain", retainHandler)
	router.GET("/goroutine", goroutineHandler)
	router.GET("/mutex", mutexHandler)
	router.GET("/block", blockHandler)
	router.GET("/io", ioHandler)
	router.GET("/error", errorHandler)
	router.GET("/db/query", dbQueryHandler)
	router.GET("/db/tx", dbTxHandler)
	router.GET("/db/pool", dbPoolHandler)
	router.GET("/rpc/call", newRPCCallHandler(router))
	router.GET("/rpc/fanout", newRPCFanoutHandler(router))
	router.GET("/rpc/retry", newRPCRetryHandler(router))
	router.GET("/rpc/timeout", newRPCTimeoutHandler(router))
	router.GET("/_internal/rpc/echo", rpcEchoInternalHandler)
	router.GET("/_internal/rpc/flaky", rpcFlakyInternalHandler)

	pprof.Register(router)

	return router
}
