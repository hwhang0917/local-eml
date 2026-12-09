# Contacts

The **Contacts** page lists everyone in your archive: every address that sent you mail, or that you sent mail to or copied. Each person has their own page with everything you've exchanged, so you can answer "what did the landlord send me, and when?" without building a search.

![The contacts page](https://hwhang0917.github.io/local-eml/img/en/contacts.webp)

## The contact list

People with the most mail are at the top. Each row shows how many emails you share, how many came from them and how many went to them, and the first and latest dates. Click a column heading to sort by it.

- **Search names and addresses** matches any part of a name or address, so `northwind` finds everyone at that company.
- **Starred** shows only the people you starred. Click the star on a row to star someone you look up often.
- **People I wrote to** keeps only people you've sent mail to yourself. That leaves out newsletters, receipts and notifications, which you only ever receive. It needs to know your own addresses (see [My addresses](#my-addresses)).

A contact is one email address. If someone wrote from several addresses, each one is its own row, and their page points to the others (see below).

You can also open a contact page from anywhere a name appears: click a sender or recipient in the Library, while reading a message, on the Attachments page, or among the top senders on the Stats page.

## A contact page

A contact page gathers everything about one person:

- **Their names and addresses.** The name shown is the one they use most. **Also wrote as** lists the other names they've used, and **Same name at** lists other addresses with the same name, which are often the same person at another job or a personal account. Click the domain to see everyone at that company in the Library.
- **Totals.** How many emails in total, how many from them and to them, and the dates of the first and most recent ones.
- **Activity.** A bar per month showing when you were in touch.
- **Conversations.** Your threads with them, newest first. Type in **Search mail with …** to find something inside just those conversations.
- **Files they sent.** Every attachment they sent you. Click one to preview it, or **See all** to open the Attachments page filtered to them.

The buttons at the top act on all of the mail you share with them:

- **Star** keeps them at hand under **Starred** on the contact list.
- **Categorize all** puts every one of those emails in a category, after asking you first. It also moves mail that was already in another category.
- **Export all** saves them as `.eml` files in a `.zip`, one `.mbox` or a PDF, the same as [exporting a selection](./search#exporting-search-results).
- **Open in Library** shows them in the Library with the `with:` filter, so you can narrow them down further.

## Searching mail with someone

Contact pages are built on the `with:` search filter, which you can also type yourself:

| Filter | Finds mail |
|---|---|
| `with:ann@example.com` | that has that exact address in From, To or Cc |
| `with:@example.com` | with anyone at that domain |
| `from:me` `to:me` `with:me` | sent by you, sent to you, or either |

`from:alice` matches any address or name containing `alice`, while `with:` needs the whole address. See [Searching](./search#search-filters) for every filter.

## My addresses {#my-addresses}

Local Eml needs to know which addresses are yours, so that you don't show up as your own top contact and so that `from:me`, `to:me`, `with:me` and **People I wrote to** work.

Until you say otherwise, it guesses: your IMAP logins, plus any address that received a large share of your mail. Those addresses are hidden from the contact list, and a note at the top of the list says so, with a link to check them.

To set them yourself, go to **Settings → My addresses**. It shows the guessed addresses, and under **Could these be yours?**, other likely ones with how much mail each received and sent. Click **Confirm** to keep the list as it is, or add and remove addresses. Once you've saved the list, Local Eml stops guessing. You can also mark an address as yours from its contact page with **This is my address**.

The Library's **Me** button uses the same list to show mail sent by you, sent to you, or not sent by you.

## For AI agents

If you've [connected an AI agent](./ai-agents), it can use the same information through the `list_contacts` and `get_contact` tools. Try asking "Who do I email the most, and what did each of the top three last write to me about?"
