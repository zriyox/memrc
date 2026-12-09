-- What we shared went out with this computer's folders in it. Now a path says
-- which repository it's in: look at each of our own once more, and send again
-- what reads differently now. Colleagues' are theirs to send.
UPDATE team_memory SET at = 0
WHERE author = (SELECT member_id FROM team WHERE team.id = team_memory.team_id);
