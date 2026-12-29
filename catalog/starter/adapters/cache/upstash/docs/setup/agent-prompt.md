Set up the upstash adapter of the cache interface from the Pacto starter
catalog in this installation. Ask which primary region each environment
uses, then read
`pacto block get adapter/cache-upstash --setup generic --registry <registry>`
and follow its steps. I create the Upstash API key and its Secret myself;
never ask me for the key, never print it and never write it into a command
line or a file. Show every command before you run it and run only the ones
I approve. When done, run the check at the end of the steps and report the
result so the readiness claim `setup-upstash-account` can be marked done.
