namespace club

data Member
  attribute memberId std.identifier
  attribute name std.text

data Group
  attribute groupId std.identifier
  relation members to club.member many

operator club.non_empty
  takes value text

implement club.non_empty use tei.text.non-empty

rule club.group.members.member_id_unique
  relation club.group.members
  attribute club.member.member_id
  is relation-unique

rule club.member.name_non_empty
  attribute club.member.name
  is club.non_empty
