package factories

import (
	"app/internal/cookiejar"
	"go.laravel.com/factory"
)

var User = factory.New(func(fake *factory.Faker) cookiejar.User {
	return cookiejar.User{Name: fake.Name(), Email: fake.Unique().Email(), Password: fake.Password()}
})
