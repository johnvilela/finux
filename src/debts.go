package main

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"finux/src/code"
	"finux/src/debt"
	"finux/src/money"
	"finux/src/transaction"
	"finux/src/ui"

	"gorm.io/gorm"
)

const debtHelp = `Manage debts

Usage: finux debt [command] [arguments]

  list [--all]                List debts (default)
  show <code|id>              Show a debt; the code alone also works
  add --title <text> --currency <code> --original <amount> [options]
  edit <code|id> [options]    Change a debt
  archive <code|id> [--yes]   Archive a debt
  restore <code|id>           Restore a debt
  link <code|id> <tx-id>...   Link one or more expense transactions
  unlink <code|id> <tx-id>... Remove payment links
  settle <code|id> [--yes]    Confirm that the creditor settled the debt
  reopen <code|id>            Reopen a settled debt to make corrections

Add and edit options: --title, --code, --description, --original,
--current, --offer, --due. Use 'none' to clear current, offer or due.
Without options, add and edit open a form in the terminal.
If you omit --code on add, Finux makes one from the title.
Use the creditor's balance before the payments linked here. Each
installment counts on its transaction date.
`

type debtValues struct {
	Title, Code, Description, Original, Current, Offer, Due *string
}

func (v *debtValues) parse(args []string, add bool) (string, string, error) {
	var currency string
	options := map[string]**string{
		"title": &v.Title, "code": &v.Code, "description": &v.Description, "original": &v.Original,
		"current": &v.Current, "offer": &v.Offer, "due": &v.Due,
	}
	command, count := "edit", 1
	if add {
		command, count = "add", 0
	}
	positional, _, err := parse(command, args, func(f *flag.FlagSet) {
		for name, target := range options {
			f.Func(name, "", func(value string) error { *target = &value; return nil })
		}
		if add {
			f.StringVar(&currency, "currency", "", "")
		}
	}, count)
	return reference(positional), currency, err
}

func (v debtValues) apply(d *debt.Debt) ([]string, error) {
	var fields []string
	for _, field := range []struct {
		name string
		text *string
		set  *string
	}{
		{"Title", v.Title, &d.Title}, {"Code", v.Code, &d.Code}, {"Description", v.Description, &d.Description},
	} {
		if field.text != nil {
			*field.set = strings.TrimSpace(*field.text)
			fields = append(fields, field.name)
		}
	}
	d.Code = code.Normalize(d.Code)
	if v.Original != nil {
		amount, err := money.Parse(*v.Original, d.Currency)
		if err != nil {
			return nil, fmt.Errorf("original: %w", err)
		}
		d.Original = amount
		fields = append(fields, "Original")
	}
	for _, field := range []struct {
		name string
		text *string
		set  **int64
	}{{"Current", v.Current, &d.Current}, {"Offer", v.Offer, &d.Offer}} {
		if field.text == nil {
			continue
		}
		*field.set = nil
		if !debtClear(*field.text) {
			amount, err := money.Parse(*field.text, d.Currency)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", strings.ToLower(field.name), err)
			}
			*field.set = &amount
		}
		fields = append(fields, field.name)
	}
	if v.Due != nil {
		d.DueDate = ""
		if !debtClear(*v.Due) {
			date, err := transaction.ParseDate(*v.Due)
			if err != nil {
				return nil, err
			}
			d.DueDate = date
		}
		fields = append(fields, "DueDate")
	}
	return fields, nil
}

func debtClear(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || strings.EqualFold(value, "none")
}

func addDebt(store *debt.Store, currency string, values debtValues) (debt.Debt, error) {
	d := debt.Debt{Currency: strings.ToUpper(strings.TrimSpace(currency))}
	if values.Title == nil || values.Original == nil || d.Currency == "" {
		return d, usageError("add: --title, --currency and --original are necessary")
	}
	if _, err := values.apply(&d); err != nil {
		return d, usageError(err.Error())
	}
	if values.Code == nil {
		var lookupErr error
		d.Code = code.Suggest(d.Title, func(value string) bool {
			taken, err := store.CodeTaken(value)
			lookupErr = err
			return taken
		})
		if lookupErr != nil {
			return d, lookupErr
		}
	}
	if err := d.Validate(); err != nil {
		return d, usageError(err.Error())
	}
	err := store.Create(&d)
	return d, err
}

func editDebt(store *debt.Store, d debt.Debt, values debtValues) (debt.Debt, error) {
	fields, err := values.apply(&d)
	if err != nil {
		return d, usageError(err.Error())
	}
	if len(fields) == 0 {
		return d, usageError("edit: give at least one option to change")
	}
	if err := d.Validate(); err != nil {
		return d, usageError(err.Error())
	}
	err = store.Update(&d, fields...)
	return d, err
}

type debtCommand struct {
	streams
	db    *gorm.DB
	store *debt.Store
}

func runDebt(args []string, io streams) int {
	for i, arg := range args {
		if arg == "-h" || arg == "--help" || i == 0 && arg == "help" {
			return write(io, debtHelp)
		}
	}
	db, err := openLedger(io)
	if err != nil {
		return exitStatus(io, "debt", err)
	}
	defer closeDatabase(db)
	c := debtCommand{streams: io, db: db, store: debt.NewStore(db)}
	handler, rest := c.list, args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		handlers := map[string]func([]string) error{
			"list": c.list, "l": c.list, "show": c.show, "add": c.add, "a": c.add, "edit": c.edit, "e": c.edit,
			"archive": c.archive, "restore": c.restore, "r": c.restore,
			"link": c.link, "unlink": c.unlink, "settle": c.settle, "reopen": c.reopen,
		}
		if selected := handlers[args[0]]; selected != nil {
			handler, rest = selected, args[1:]
		} else {
			handler = c.show
		}
	}
	return exitStatus(io, "debt", handler(rest))
}

func (c debtCommand) print(output string, err error) error {
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(c.stdout, output)
	return err
}

func (c debtCommand) find(ref string, archived bool) (debt.Debt, error) {
	if ref == "" {
		return debt.Debt{}, usageError("a debt code or id is necessary")
	}
	d, err := c.store.Find(ref, archived)
	if errors.Is(err, debt.ErrNotFound) {
		return d, fmt.Errorf("%w: %s", err, ref)
	}
	return d, err
}

func (c debtCommand) list(args []string) error {
	var all bool
	if _, _, err := parse("list", args, func(f *flag.FlagSet) { f.BoolVar(&all, "all", false, "") }, 0); err != nil {
		return err
	}
	debts, err := c.store.List(all)
	if err != nil {
		return err
	}
	if _, err := loadDebtPayments(c.db, debts, today()); err != nil {
		return err
	}
	if !c.interactive || len(debts) == 0 {
		return c.print(ui.DebtTable(debts, today(), c.plain, c.recordSink()), nil)
	}
	index, err := pick("Debts", "debt", "debts", ui.DebtEntries(debts, today()))
	if errors.Is(err, cancelled) {
		return nil
	}
	if err != nil {
		return err
	}
	return c.detail(debts[index])
}

func (c debtCommand) show(args []string) error {
	positional, _, err := parse("show", args, nil, 1)
	if err != nil {
		return err
	}
	d, err := c.find(reference(positional), true)
	if err != nil {
		return err
	}
	return c.detail(d)
}

func (c debtCommand) detail(d debt.Debt) error {
	debts := []debt.Debt{d}
	payments, err := loadDebtPayments(c.db, debts, today())
	if err != nil {
		return err
	}
	output := ui.DebtDetails(debts[0], today())
	if rows := payments[d.ID]; len(rows) > 0 {
		if c.report != nil {
			c.report.transactions(rows, "")
		} else {
			output += "\nLinked payments\n" + ui.TransactionTable(rows, c.plain)
		}
	}
	return c.print(output, nil)
}

func (c debtCommand) add(args []string) error {
	if c.interactive && len(args) == 0 {
		draft, err := c.form(debt.Debt{}, false)
		if err != nil {
			return err
		}
		return c.print(ui.Success("Debt "+draft.Code+" created")+"\n", c.store.Create(&draft))
	}
	var values debtValues
	_, currency, err := values.parse(args, true)
	if err != nil {
		return err
	}
	d, err := addDebt(c.store, currency, values)
	return c.print(ui.Success("Debt "+d.Code+" created")+"\n", err)
}

func (c debtCommand) edit(args []string) error {
	var values debtValues
	ref, _, err := values.parse(args, false)
	if err != nil {
		return err
	}
	d, err := c.find(ref, false)
	if err != nil {
		return err
	}
	if c.interactive && len(args) <= 1 {
		changed, err := c.form(d, true)
		if err != nil {
			return err
		}
		fields := []string{"Title", "Code", "Description", "DueDate"}
		if d.Original != changed.Original || !equalAmount(d.Current, changed.Current) || !equalAmount(d.Offer, changed.Offer) {
			fields = append(fields, "Original", "Current", "Offer")
		}
		return c.print(ui.Success("Debt "+changed.Code+" updated")+"\n", c.store.Update(&changed, fields...))
	}
	d, err = editDebt(c.store, d, values)
	return c.print(ui.Success("Debt "+d.Code+" updated")+"\n", err)
}

func equalAmount(a, b *int64) bool { return a == b || a != nil && b != nil && *a == *b }

func (c debtCommand) form(d debt.Debt, edit bool) (debt.Debt, error) {
	form, err := program(ui.NewDebtForm(d, edit, func(value string) bool {
		if value == d.Code {
			return false
		}
		taken, err := c.store.CodeTaken(value)
		return err == nil && taken
	}))
	if err != nil {
		return d, err
	}
	if !form.Submitted() {
		return d, cancelled
	}
	return form.Debt(), nil
}

func (c debtCommand) archive(args []string) error {
	d, err := c.confirm(args, "archive", "Archive")
	if err != nil {
		return err
	}
	return c.print(ui.Success("Debt "+d.Code+" archived")+"\n", c.store.Archive(d.ID))
}

func (c debtCommand) restore(args []string) error {
	positional, _, err := parse("restore", args, nil, 1)
	if err != nil {
		return err
	}
	d, err := c.find(reference(positional), true)
	if err != nil {
		return err
	}
	if !d.Archived() {
		return fmt.Errorf("debt %s is not archived", d.Code)
	}
	return c.print(ui.Success("Debt "+d.Code+" restored")+"\n", c.store.Restore(d.ID))
}

func (c debtCommand) confirm(args []string, command, label string) (debt.Debt, error) {
	var yes bool
	positional, _, err := parse(command, args, func(f *flag.FlagSet) { f.BoolVar(&yes, "yes", false, "") }, 1)
	if err != nil {
		return debt.Debt{}, err
	}
	d, err := c.find(reference(positional), false)
	if err != nil || yes {
		return d, err
	}
	if !c.interactive {
		return d, usageError("--yes is necessary when input is not a terminal")
	}
	prompt, err := program(ui.NewConfirm(label+" debt "+d.Code+" ("+d.Title+")?", label, false))
	if err == nil && !prompt.Confirmed() {
		err = cancelled
	}
	return d, err
}
