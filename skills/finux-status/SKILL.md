---
name: finux-status
description: Gives a short summary of the situation of today from the data in Finux, the personal finance manager of the user, covering the bills that are overdue, the bills due before the month ends, the balance of each account and their total, the incomes to come, the money that is free until the end of the month and for each day, a forecast of the spending of the month, the budgets near or over their limit, the limit in use of each credit card and the notes that are due. Use it for "status", "summary", "resumo", "how am I today", "what is my situation", "what do I have to pay", "how much can I spend", "will my money last the month", "daily check". It only reads data.
---

# Status of today in Finux

Tell the user where they are today, on one screen: what is late, what
comes, what they have and what they can spend until the month ends. This
skill reads data; it changes nothing.

## Before you start

- Reach Finux as [references/access.md](references/access.md) tells: MCP
  tools first, the CLI when there are none.
- The meaning of types, totals, bills and statuses is in
  [references/concepts.md](references/concepts.md). The arguments of each
  tool are in [references/tools.md](references/tools.md).

## Rules for the numbers

- Add `minor` values with a script or a calculator tool, not in your
  head.
- Keep each currency apart. Never add two currencies. With more than one
  currency, give the parts with money one time for each currency.
- Transfers and payments are not spending. Count expenses and incomes
  only.
- The balance of an account counts the transactions up to today.
- A purchase on a credit card is spending on its date, but it takes no
  money from an account. The payment of the bill does.
- A schedule is not a transaction. It changes no balance until
  `schedule_pay`.
- The month is the calendar month of today. "Days left" counts today:
  on the last day of the month it is 1.
- The lists leave out the accounts, the credit cards and the
  transactions of other persons (the ones with an `owner`). Report the
  money of the user only. Send `include_others: true` only when the user
  asks for that person, and then report that person apart.
- Do not invent a number. When a part has no data, leave it out.

## Steps

### 1. Read the data

- `account_list` for the balances.
- `credit_card_list`, and `credit_card_show` for each card: the limit,
  the open bill and the bills that wait for a payment.
- `schedule_list` for the scheduled transactions.
- `transaction_list` with `date` of the current month. Read all pages:
  add 100 to `offset` until you have `total`.
- `budget_list` for the status of each budget.
- `note_list` with `status: due`.

### 2. Overdue

List each of these, the oldest first, with the title, the value, the
date and the days late:

- A bill of a credit card with `status` `late`.
- An expense schedule with a date in `due` before today. One schedule
  can have more than one such date: each one is a line.

A schedule in `due` waits for a confirmation: the user can have paid it
and not told Finux. Say so in one line after the list, and offer to
record the payments. Do not record them in this skill.

### 3. Due before the month ends

List each of these, the nearest first, with the title, the value, the
date and the days until it:

- A bill of a credit card that is not paid, with `due_on` from today to
  the last day of the month. A `closed` bill has its final `total`. An
  `open` bill can still grow: say so.
- An expense schedule with a date from today to the last day of the
  month: a date in `due` that is today, `next`, and the occurrences
  after `next` that `repeats` puts in the month (a schedule
  `every week` can have four more).

Mark the ones due in the next 3 days. Mark a schedule with `automatic`:
Finux pays it by itself when the setting is on.

### 4. Accounts

Each account with its balance, then the total. Mark an account with a
balance below zero.

### 5. Income to come

The income schedules with a date in `due`, or an occurrence from today
to the last day of the month. An income in `due` before today waits for
a confirmation: ask if the money came.

### 6. The end of the month

Calculate these, for each currency:

- **To pay** = the total of step 2 plus the total of step 3, without the
  schedules that have a `credit_card`: they go to a bill and take no
  money from an account this month. Without also the bills of the
  credit cards of other persons.
- **Free money** = the total of the accounts − to pay.
- **Free money with the income** = free money + the total of step 5.
  Give the two numbers: the income is a plan, not money in the account.
- **For each day** = free money ÷ days left. Give it also with the
  income. When free money is below zero, do not divide: say how much
  is missing.

Then the forecast of the spending of the month. Use the transactions of
the current month with `type` `expense`:

- **Spent** = the expenses with a `date` up to today.
- **Committed** = the expenses with a `date` after today (`status`
  `pending`, for example the parts of purchases in installments) plus
  the expense schedules of steps 2 and 3.
- **Daily pace** = the expenses up to today that have no `schedule` and
  no `installment`, ÷ the days of the month up to today. The fixed
  bills and the parts are in "committed", so the pace is the spending
  of each day: market, transport, restaurants.
- **Forecast** = spent + committed + daily pace × (days left − 1). Today
  is already in the pace.

Compare the daily pace with "for each day". When the pace is higher, say
on which day the free money ends at this pace: free money ÷ daily pace,
in days from today. The pace also counts purchases on a credit card,
which take money from an account only when the bill is paid: say this
when most of the spending is on cards.

With less than 5 days of the month up to today, the pace is weak. Read
`transaction_list` of the month before, use its pace (all its days), and
say that the pace is the one of last month.

Call the forecast an estimate. One large purchase without a schedule
makes the pace too high: when one expense is more than half of the
total of the pace, name it and give the pace also without it.

### 7. Budgets, limits and notes

- **Budgets:** one line for each budget with `status` `over` or `near`:
  what it spent, what it had (`available` of `current`), the percent
  and the day the period ends. The ones that are `over` come first.
  Leave out the budgets that are `ok`.
- **Limit in use:** for each credit card, `used`, `available` and `used`
  ÷ `limit` in percent. Warn above 70%. Above 90%, say that the next
  purchases can be refused. When `off_limit` of the card is not zero,
  report the amount still payable outside the limit. When
  `permanent_off_limit` is nonzero, give that portion.
- **Notes:** the title and the reminder date of each note that is due.

### 8. Answer

Lead with one sentence: the most urgent fact, or "nothing is late" with
the free money until the end of the month. Then use this order and
leave out an empty part:

1. **Overdue**
2. **Due before the month ends**, with its total
3. **Accounts**, with their total
4. **Income to come**
5. **Until the end of the month:** days left, to pay, free money, for
   each day, with and without the income
6. **Forecast:** spent, committed, daily pace, forecast of the month
7. **Budgets**
8. **Credit cards**
9. **Notes**

Show amounts with `formatted`. Use a short table for a part with three
or more lines and one sentence for the others. Keep the answer on one
screen. Give facts, not judgments about how the user spends.

Example of the two parts with the estimate:

```
Until the end of the month (12 days left)
  To pay          R$ 1.850,00
  Free money      R$ 2.400,00   R$ 200,00 for each day
  With the income R$ 7.400,00   R$ 616,67 for each day

Forecast (estimate)
  Spent R$ 3.100,00 + committed R$ 1.850,00 + R$ 140,00 a day
  The month ends near R$ 6.490,00
```

## When the user asks one narrow question

"What do I have to pay?" needs only steps 2 and 3. "How much can I
spend?" needs the steps up to 6 and the two parts with the estimate.
Do the part that answers the question, and always give a late bill.

## Related skills

To pay a bill of a credit card, use the skill finux-credit-card-bills.
To record that a scheduled bill is paid, use finux-log-transactions. For
a report of a full month, use finux-period-review. For trends of several
months and recurring charges, use finux-coach.
