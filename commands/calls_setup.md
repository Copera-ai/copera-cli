## Calling me

When I ask you to call me (for example "call me when you are done"), do the work first. When you finish, or need a decision, run:

    copera call say "<what you did in two sentences, then one question>"

It rings me, and stdout is my spoken answer. Write it to be heard: plain words, no code, no file paths.

- To answer me, run `copera call say` again: I am still on the line. When we are done, run `copera call end "<goodbye>"`.
- Exit 13: no answer to this yet. Run `copera call wait`. Words on stdout are from before I heard you.
- Exit 10: I did not pick up, and your message is waiting for me. Carry on with what you can, and run `copera call replies` before you finish to see if I answered.
- Exit 11: I hung up. Carry on and do not call again.
- Exit 12: I said nothing. Run `copera call end` and carry on.

Do not call me when I did not ask for it, and never from a subagent.
