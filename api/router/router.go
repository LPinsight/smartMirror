package api

import (
	"net/http"

	"github.com/LPinsight/smartMirror/handler"
	"github.com/LPinsight/smartMirror/service"
	"github.com/LPinsight/smartMirror/websocket"
	"github.com/gorilla/mux"
)

func NewRouter(wsService *websocket.WebSocketService, pluginService *service.PluginService) http.Handler {
	router := mux.NewRouter()
	router.Use(enableCORS)

	// WebSocket
	router.HandleFunc("/ws", wsService.Handler)
	websocketRouter := router.PathPrefix("/ws").Subrouter()
	websocketRouter.HandleFunc("", wsService.Handler)
	websocketRouter.HandleFunc("/status", handler.GetWebSocketStatus).Methods("GET", "OPTIONS")

	// Main API routes
	router.HandleFunc("/version", handler.GetVersion).Methods("GET", "OPTIONS")
	router.HandleFunc("/health", handler.HealthCheckHandler).Methods("GET", "OPTIONS")
	router.HandleFunc("/calendar/ics", handler.GetCalendarICS).Methods("POST", "OPTIONS")

	// /db
	databaseRouter := router.PathPrefix("/db").Subrouter()
	databaseRouter.HandleFunc("/status", handler.GetDatabaseStatus).Methods("GET", "OPTIONS")
	databaseRouter.HandleFunc("/config", handler.GetDatabaseConfig).Methods("GET", "OPTIONS")
	databaseRouter.HandleFunc("/config", handler.SaveDatabaseConfig).Methods("POST", "OPTIONS")
	databaseRouter.HandleFunc("/test", handler.TestDatabaseConnection).Methods("POST", "OPTIONS")

	// /display
	displayRouter := router.PathPrefix("/display").Subrouter()
	displayRouter.HandleFunc("", handler.CreateDisplayHandler).Methods("POST", "OPTIONS")

	// /display/<id>
	displayById := displayRouter.PathPrefix("/{id:D-[0-9a-fA-F-]+}").Subrouter()
	displayById.HandleFunc("", handler.GetDisplayByIDHandler).Methods("GET", "OPTIONS")
	displayById.HandleFunc("", handler.UpdateDisplayHandler).Methods("PUT", "OPTIONS")
	displayById.HandleFunc("", handler.DeleteDisplayHandler).Methods("DELETE", "OPTIONS")
	displayById.HandleFunc("/location", handler.SetDisplayLocationHandler).Methods("PUT", "OPTIONS")
	displayById.HandleFunc("/active", handler.SetActiveDisplayHandler).Methods("PUT", "OPTIONS")

	// /display/<id>/widget
	widgetRouter := displayById.PathPrefix("/widget").Subrouter()
	widgetRouter.HandleFunc("", handler.AddWidgetToDisplay).Methods("POST", "OPTIONS")

	// /display/<id>/widget/<wid>
	WidgetById := widgetRouter.PathPrefix("/{wid:W-[0-9a-fA-F-]+}").Subrouter()
	WidgetById.HandleFunc("", handler.RemoveWidgetFromDisplay).Methods("DELETE", "OPTIONS")
	WidgetById.HandleFunc("", handler.UpdateWidget).Methods("PUT", "OPTIONS")
	WidgetById.HandleFunc("/config", handler.UpdateWidgetConfig).Methods("PUT", "OPTIONS")

	// /displays
	displaysRouter := router.PathPrefix("/displays").Subrouter()
	displaysRouter.HandleFunc("", handler.GetAllDisplaysHandler).Methods("GET", "OPTIONS")

	// /plugins
	pluginRouter := router.PathPrefix("/plugins").Subrouter()
	RegisterPlugins(pluginRouter, pluginService)

	return router
}

func enableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		// w.Header().Set("Access-Control-Allow-Origin", "http://localhost:4200")
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		// w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}
