You can enable SweetEngine for non-root users in a secure method by using the following commands

``` 
# Following commands assume that you put `sweet` binary to /usr/local/bin
add sweet
addgroup <username> sweet
chgrp sweet /usr/local/bin/sweet
chmod 0750 /usr/local/bin/sweet
setcap "cap_net_raw,cap_net_admin+eip" /usr/local/bin/sweet
```
 
As a brief explanation of the above.
* We create a group called sweet. 
* We then add the user you want to the new group so they will be able to use sweet without sudo
* We then change the user/group of sweet binary the new group.
* We then make sure the permissions are set on sweet binary so that members of the group can execute it but other normal users cannot.
* We then use `setcap` to give the CAP_NET_RAW and CAP_NET_ADMIN privilege to the executable when it runs. This is so that SweetEngine can open its raw socket which is not normally permitted unless you are root.