package socket_io

import (
	"encoding/json"
	"fmt"

	soc "github.com/zishang520/socket.io/socket"
)

// TrackUser maps a userID to their socket ID
func (s *SocketIOService) TrackUser(userID string, socketID soc.SocketId, socket *soc.Socket) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.userSockets[userID] = socketID
	s.userSocketPtrs[userID] = socket
}

// UntrackUser removes a user's socket mapping
func (s *SocketIOService) UntrackUser(userID string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.userSockets, userID)
	delete(s.userSocketPtrs, userID)
}

// GetSocketID returns the socket ID for a user
func (s *SocketIOService) GetSocketID(userID string) (soc.SocketId, bool) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	socketID, exists := s.userSockets[userID]
	return socketID, exists
}

// GetSocketID returns the socket ID for a user
func (s *SocketIOService) GetSocketPtr(userID string) (*soc.Socket, bool) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	socketID, exists := s.userSocketPtrs[userID]
	return socketID, exists
}


// EmitToUser sends an event to a specific user
func (s *SocketIOService) EmitToUser(userID, event string, data interface{}) error {
	s.mutex.RLock()
	socketID, exists := s.userSockets[userID]
	s.mutex.RUnlock()

	if !exists {
		return fmt.Errorf("user %s not connected", userID)
	}

	jsonData, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		return err
	}

	// Emit to specific socket
	return s.server.Of("/", nil).To(soc.Room(socketID)).Emit(event, string(jsonData))

}

// EmitToUsers sends an event to multiple users
func (s *SocketIOService) EmitToUsers(userIDs []string, event string, data interface{}) error {
	jsonData, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		return err
	}

	s.mutex.RLock()
	defer s.mutex.RUnlock()

	sentCount := 0
	for _, userID := range userIDs {
		if socketID, exists := s.userSockets[userID]; exists {
			if err := s.server.Of("/", nil).To(soc.Room(socketID)).Emit(event, string(jsonData)); err != nil {
				sentCount++
			}

		}
	}

	if sentCount == 0 {
		return fmt.Errorf("no users were online")
	}

	return nil
}

// BroadcastToAll sends an event to all connected clients
func (s *SocketIOService) BroadcastToAll(event string, data interface{}) error {
	jsonData, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		return err
	}

	// Broadcast to all clients
	return s.server.Of("/", nil).Emit(event, string(jsonData))

}

// IsUserOnline checks if a user is connected
func (s *SocketIOService) IsUserOnline(userID string) bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	_, exists := s.userSockets[userID]
	return exists
}

// GetOnlineUsers returns all online user IDs
func (s *SocketIOService) GetOnlineUsers() []string {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	users := make([]string, 0, len(s.userSockets))
	for userID := range s.userSockets {
		users = append(users, userID)
	}
	return users
}

// GetOnlineCount returns the number of online users
func (s *SocketIOService) GetOnlineCount() int {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return len(s.userSockets)
}



// HasActiveConnections returns whether there are any connections
func (s *SocketIOService) HasActiveConnections() bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return len(s.userSockets) > 0
}

// GetServer returns the underlying Socket.IO server for advanced usage
func (s *SocketIOService) GetServer() *soc.Server {
	return s.server
}
