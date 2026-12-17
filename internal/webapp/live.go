package webapp

import (
	"go.laravel.com/web"
)

// live streams every new, deleted and cleared message to the browser, which
// refreshes the page's lists when one touches them.
func (s *server) live(r *web.Request) *web.Response {
	return web.EventStream{
		Stream: func(send func(web.Event) error) error {
			received, stop := s.hub.Subscribe(64)
			defer stop()
			for {
				select {
				case <-r.Done():
					return nil
				case e := <-received:
					if err := send(web.Event{Name: string(e.Kind), Data: e}); err != nil {
						return err
					}
				}
			}
		},
		WithoutEndEvent: true,
	}.Response()
}
