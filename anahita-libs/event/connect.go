package event

import (
	"errors"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type ConfigInterface interface {
	GetAmqpAddr() string
}

// connectToRabbit tries to connect to RabbitMQ, for up to 30 seconds,
// over TLS as AMQP_TLS says (tls.go). A setting that is wrong is an error
// at once, not waited out.
func ConnectToAMQP(config ConfigInterface) (*amqp.Connection, error) {
	var (
		counts int64
		conn   *amqp.Connection
	)

	settings, err := AMQPTLSFromEnv()
	if err != nil {
		return nil, err
	}
	if _, err := tlsConfigFor(config.GetAmqpAddr(), settings); err != nil {
		return nil, err
	}

	for {
		connection, err := dial(config.GetAmqpAddr())
		if err != nil {
			fmt.Println("RabbitMQ not ready...")
			counts++
		} else {
			fmt.Println()
			conn = connection
			break
		}

		if counts > AmqpConnCounts {
			fmt.Println(err)
			return nil, errors.New("cannot connect to rabbit")
		}
		fmt.Println("Backing off for 2 seconds...")
		time.Sleep(2 * time.Second)
		continue
	}

	fmt.Println("Connected to RabbitMQ!")

	return conn, nil
}
