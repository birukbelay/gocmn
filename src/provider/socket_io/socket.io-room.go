package socket_io

import (
	"encoding/json"
	"fmt"

	soc "github.com/zishang520/socket.io/socket"
)

// JoinRoom adds a user to a room
func (s *SocketIOService) JoinRoomSocPtr(userID string, roomName SocketRoom) error {
	s.mutex.RLock()
	socketPtr, exists := s.userSocketPtrs[userID]
	defer s.mutex.RUnlock()

	if !exists {
		return fmt.Errorf("user %s not connected", userID)
	}
	if socketPtr == nil {
		return fmt.Errorf("socket not found for user %s", userID)
	}
	// Join the room
	socketPtr.Join(soc.Room(roomName))
	return nil
}

// JoinRoom adds a user to a room
func (s *SocketIOService) JoinUsersToRoomWithSocketPtr(userID []string, roomName SocketRoom) error {

	s.mutex.RLock()
	for _, userID := range userID {
		socketPtr, exists := s.userSocketPtrs[userID]
		if exists && socketPtr != nil {
			socketPtr.Join(soc.Room(roomName))
		}
	}
	s.mutex.RUnlock()
	return nil
}

// EmitToRoom sends an event to all users in a room
func (s *SocketIOService) EmitToRoom(roomName, event string, data interface{}) error {
	jsonData, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		return err
	}

	// Emit to room using native Socket.IO room support
	return s.server.Of("/", nil).To(soc.Room(roomName)).Emit(event, string(jsonData))
}

//=======================================   Depricated: instead of iterating use the upper one ======================================|
//===================================================================================================================================|

// JoinRoom adds a user to a room
func (s *SocketIOService) JoinRoom(userID string, roomName SocketRoom) error {
	s.mutex.RLock()
	socketID, exists := s.userSockets[userID]
	s.mutex.RUnlock()

	if !exists {
		return fmt.Errorf("user %s not connected", userID)
	}

	// Get the socket from the server
	sockets := s.server.Of("/", nil).Sockets()
	var users_socket *soc.Socket
	sockets.Range(func(sid soc.SocketId, sock *soc.Socket) bool {
		if sid == socketID {
			users_socket = sock
			return false // stop iteration
		}
		return true // continue
	})

	if users_socket == nil {
		return fmt.Errorf("socket not found for user %s", userID)
	}

	// Join the room
	users_socket.Join(soc.Room(roomName))
	return nil
}

// JoinRoom adds a user to a room
// @ depreicated use the other one
func (s *SocketIOService) JoinUsersToRoom(userID []string, roomName SocketRoom) error {

	//FOR EACH USER ID get the socketID
	socketIdMap := map[soc.SocketId]string{}
	s.mutex.RLock()
	for _, userID := range userID {
		socketID, exists := s.userSockets[userID]
		if exists {
			socketIdMap[socketID] = userID
		}
	}
	// socketID, exists := s.userSockets[userID]
	s.mutex.RUnlock()

	// if !exists {
	// 	return fmt.Errorf("user %s not connected", userID)
	// }

	// Get the socket from the server
	all_sockets := s.server.Of("/", nil).Sockets()

	// var users_socket *soc.Socket
	var socketMap map[string]*soc.Socket
	all_sockets.Range(func(sid soc.SocketId, sock *soc.Socket) bool {
		users_id, exists := socketIdMap[sid]
		if exists {
			socketMap[users_id] = sock
		}
		return true // continue
	})

	// if users_socket == nil {
	// 	return fmt.Errorf("socket not found for user %s", userID)
	// }
	for _, socket := range socketMap {
		if socket != nil {
			socket.Join(soc.Room(roomName))
		}
	}
	return nil
}

// LeaveRoom removes a user from a room
func (s *SocketIOService) LeaveRoom(userID string, roomName SocketRoom) error {
	s.mutex.RLock()
	socketID, exists := s.userSockets[userID]
	s.mutex.RUnlock()

	if !exists {
		return fmt.Errorf("user %s not connected", userID)
	}

	// Get the socket from the server
	sockets := s.server.Of("/", nil).Sockets()

	var socket *soc.Socket
	sockets.Range(func(sid soc.SocketId, sock *soc.Socket) bool {
		if sid == socketID {
			socket = sock
			return false // stop iteration
		}
		return true // continue
	})

	if socket == nil {
		return fmt.Errorf("socket not found for user %s", userID)
	}

	socket.Leave(soc.Room(roomName))
	return nil
}

//===================================
//
//=========



// GetRoomSockets returns all socket IDs in a room
func (s *SocketIOService) GetRoomSockets(roomName SocketRoom) []soc.SocketId {
	socketIDs := make([]soc.SocketId, 0)

	// Iterate through all sockets and check if they're in the room
	s.server.Of("/", nil).Sockets().Range(func(sid soc.SocketId, sock *soc.Socket) bool {
		//rooms is list of rooms the socket is in
		rooms := sock.Rooms()
		//check if the room is in the list of rooms
		if rooms.Has(soc.Room(roomName)) {
			//add the socketID to the list, of socketIDs the room has
			socketIDs = append(socketIDs, sid)
		}
		return true
	})

	return socketIDs
}

// GetRoomUsersWithSocketID returns all userIds in a room
func (s *SocketIOService) GetRoomUsersWithSocketID(roomName SocketRoom) []SockUser {
	// Get the namespace (default is "/")
	namespace := s.server.Of("/", nil)
	namespaceSockets := namespace.Sockets()

	// Get all socket IDs in the room
	socketIds := namespace.In(soc.Room(roomName)).FetchSockets()

	socketIDs := []SockUser{}
	for _, socket := range socketIds {
		sock, ok := namespaceSockets.Load(socket.Id())
		if !ok || sock == nil {
			continue
		}
		// connections = append(connections, conn)

		// if conn := namespace.Sockets()[socket.Id()]; conn != nil {
		//     connections = append(connections, conn)
		// }
		userID, ok := s.socketUserID[socket.Id()]
		if !ok {
			continue
		}
		socketIDs = append(socketIDs, SockUser{
			UserID:   userID,
			SocketID: socket.Id(),
		})
	}

	return socketIDs
}

// // Method 1: Get all socket IDs in a room
// func GetSocketsInRoom(server *soc.Server, roomName string) []string {

// }

// GetRoomUsers returns all user IDs in a room (reverse lookup)
func (s *SocketIOService) GetRoomUsers(roomName SocketRoom) []string {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	roomSocketIDs := s.GetRoomSockets(roomName)
	socketIDMap := make(map[soc.SocketId]bool)
	for _, sid := range roomSocketIDs {
		socketIDMap[sid] = true
	}

	userIds := make([]string, 0)
	for userID, socketID := range s.userSockets {
		if socketIDMap[socketID] {
			userIds = append(userIds, userID)
		}
	}
	return userIds
}

// GetUserRooms returns all rooms a user is in
func (s *SocketIOService) GetUserRooms(userID string) []SocketRoom {
	s.mutex.RLock()
	socketID, exists := s.userSockets[userID]
	s.mutex.RUnlock()

	if !exists {
		return []SocketRoom{}
	}

	// Get the socket from the server
	sockets := s.server.Of("/", nil).Sockets()
	var socket *soc.Socket
	sockets.Range(func(sid soc.SocketId, sock *soc.Socket) bool {
		if sid == socketID {
			socket = sock
			return false // stop iteration
		}
		return true // continue
	})

	if socket == nil {
		return []SocketRoom{}
	}

	rooms := make([]SocketRoom, 0)
	socketRooms := socket.Rooms()

	// Convert Set to slice
	roomKeys := socketRooms.Keys()
	for _, room := range roomKeys {
		// Skip the socket's own room (socket ID)
		if string(room) != string(socketID) {
			rooms = append(rooms, SocketRoom(room))
		}
	}

	return rooms
}
