package memory

import (
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("MemoryStore internal decode handling", func() {
	It("returns an error when stored session bytes cannot be decoded", func() {
		store := New(MemoryConfig{})
		defer store.Close()

		store.mu.Lock()
		store.entries["corrupt"] = memoryEntry{name: "sid", data: []byte{0xff, 0x00, 0xfe, 0x01}}
		store.mu.Unlock()

		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		req.AddCookie(&http.Cookie{Name: "sid", Value: "corrupt"})
		_, err := store.New(req, "sid")
		Expect(err).To(HaveOccurred())
	})
})
