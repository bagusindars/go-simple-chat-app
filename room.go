package main

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type room struct {
	clients map[*client]bool
	join    chan *client
	leave   chan *client

	//holds incoming message that should be forwarded to other clients
	forward chan []byte
}

func newRoom() *room {
	return &room{
		forward: make(chan []byte),
		join:    make(chan *client),
		leave:   make(chan *client),
		clients: make(map[*client]bool),
	}
}

func (r *room) run() {
	for {
		select {
		case client := <-r.join:
			r.clients[client] = true
		case client := <-r.leave:
			delete(r.clients, client)
			close(client.receive)
		case msg := <-r.forward:
			for client := range r.clients {
				client.receive <- msg
			}
		}
	}
}

var rooms = make(map[string]*room)
var mu sync.Mutex

func getRoom(name string) *room {
	mu.Lock()
	defer mu.Unlock()

	if r, ok := rooms[name]; ok {
		return r
	}

	r := newRoom()
	rooms[name] = r

	go r.run()
	return r
}

const (
	socketBufferSize  = 1024
	messageBufferSize = 256
)

var upgrader = &websocket.Upgrader{ReadBufferSize: socketBufferSize, WriteBufferSize: messageBufferSize}

func (r *room) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	roomName := req.URL.Query().Get("room")
	if roomName == "" {
		http.Error(w, "Room name required", http.StatusBadRequest)
	}

	realRoom := getRoom(roomName)

	socket, err := upgrader.Upgrade(w, req, nil)

	if err != nil {
		log.Fatal("ServerHTTP:", err)
	}

	random := rand.New(rand.NewSource(time.Now().UnixNano()))
	client := &client{
		socket:  socket,
		receive: make(chan []byte, messageBufferSize),
		room:    r,
		name:    fmt.Sprintf("User_%d", random.Intn(1000)),
	}

	realRoom.join <- client

	defer func() {
		r.leave <- client
	}()

	go client.write()
	client.read()
}
