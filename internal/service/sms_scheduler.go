package service

import (
	"context"
	"log"
	"time"
	_ "time/tzdata"

	"github.com/robfig/cron/v3"
)

// StartBirthdayCron polls the database once a minute in Tehran time.
// A missed configured time is picked up on the next tick that same day.
func StartBirthdayCron(ctx context.Context, runner *BirthdayRunner) (stop func(), err error) {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return nil, err
	}
	ctx, shutdown := context.WithCancel(ctx)
	c := cron.New(cron.WithLocation(loc), cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger)))
	_, err = c.AddFunc("* * * * *", func() {
		now := time.Now().In(loc)
		deadline := now.Add(BirthdayRunTimeout)
		midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, loc)
		if midnight.Before(deadline) {
			deadline = midnight
		}
		runCtx, cancel := context.WithDeadline(ctx, deadline)
		defer cancel()
		if err := runner.Run(runCtx, now); err != nil && ctx.Err() == nil {
			log.Printf("birthday cron error: %v", err)
		}
	})
	if err != nil {
		shutdown()
		return nil, err
	}
	c.Start()
	log.Print("sms: birthday cron started (every minute, Asia/Tehran)")
	return func() {
		shutdown()
		<-c.Stop().Done()
		log.Print("sms: birthday cron stopped")
	}, nil
}
