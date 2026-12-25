# Setting up

[Documentation](README.md) › Setting up

The pages to read, in order, to put an Anahita server on the web: for a college or
a university, a newsroom, a library, a research group, a non-profit or any community of
your own. The web app is a separate repository, anahita-web; its pages are
linked where they come in.

1. [Getting started](getting-started.md): run the whole stack on your own
   machine first, and sign in to it. Then the web app's
   [Getting started](https://github.com/anahitasocial/anahita-web/blob/main/docs/getting-started.md).
2. [Configuration](configuration.md): every setting. The ones to decide
   before anybody signs up are the server's name
   ([Server identity](configuration.md#server-identity)), who may join
   ([Registration](configuration.md#registration)), what visitors may read
   ([Privacy of the installation](configuration.md#privacy-of-the-installation)),
   and the first super administrator
   ([First super administrator](configuration.md#first-super-administrator)).
3. [Registration and agreements](registration.md): how people join, the
   approval queue, invitations, and your Terms of Service and Privacy Policy.
4. [Privacy](privacy.md): who can see a post, a profile and the server, and the
   two settings that decide it for the whole installation.
5. [Deploying](deploying.md): a live server on Kubernetes, on any provider.
   Hostnames, certificates, object storage, and the database. On Amazon EKS,
   [Deploying on EKS](deploying-eks.md) is an example from an empty account,
   to adapt with your own sizes. The web app is built and hosted on its own:
   [Deploying the web app](https://github.com/anahitasocial/anahita-web/blob/main/docs/deploying.md).
6. [Federation](federation.md#setting-it-up): federating with other
   servers. It is off until you turn it on, and each profile then chooses for
   itself. Choose the names first: they are for good.
7. The services a server may run or leave out. Each page says what happens
   without it:
   1. [Videos](videos.md#running-it-and-not-running-it)
   2. [Link previews](link-previews.md#running-it-and-not-running-it)
   3. [Recommendations](recommendations.md#running-it-and-not-running-it)
   4. [Download your data](data-export.md#running-it-and-not-running-it)
   5. [The web shell](web-shell.md#running-it), which gives each shared link
      its own title and picture
   6. [Channels](channels.md): a profile for an organization or a project, posted on by its admins, which may read a website's feed

Next: [Customising](customising.md), then
[Operating](operating.md).
