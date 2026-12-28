package main

import (
	"flag"
	"fmt"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

func cmdGC(args []string) error {
	fs := flag.NewFlagSet("gc", flag.ContinueOnError)
	storeFlag := fs.String("store", "", "physical store root (contains store/ and gcroots/)")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *storeFlag == "" {
		return usagef("gc requires --store")
	}
	st, err := local.OpenStore(*storeFlag)
	if err != nil {
		return err
	}
	defer st.Close()
	deleted, err := st.CollectGarbage()
	if err != nil {
		return err
	}
	for _, p := range deleted {
		fmt.Println(p)
	}
	return nil
}
