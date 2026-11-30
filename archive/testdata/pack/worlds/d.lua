-- d: a size that is no multiple of 4, so the next offset has its low two bits set
local t = {}
for i = 1, 10 do
	t[i] = i * i
end
return t
